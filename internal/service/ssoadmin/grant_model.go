package ssoadmin

import (
	"regexp"
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/aws/aws-sdk-go-v2/aws"
	sdk "github.com/aws/aws-sdk-go-v2/service/ssoadmin/types"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

// Decode only fully known payloads. A nil pointer represents an unselected grant.
type grantModel struct {
	ARN               types.String       `tfsdk:"application_arn"`
	AuthorizationCode *authorizationCode `tfsdk:"authorization_code"`
	JWTBearer         *jwtBearer         `tfsdk:"jwt_bearer"`
	RefreshToken      *bool              `tfsdk:"refresh_token"`
	TokenExchange     *bool              `tfsdk:"token_exchange"`
}

type authorizationCode struct {
	RedirectURIs []string `tfsdk:"redirect_uris"`
}

type jwtBearer struct {
	Issuers []tokenIssuer `tfsdk:"authorized_token_issuers"`
}

type tokenIssuer struct {
	ARN       string   `tfsdk:"trusted_token_issuer_arn"`
	Audiences []string `tfsdk:"authorized_audiences"`
}

var issuerARNPattern = regexp.MustCompile(`^arn:aws(-[a-z]{1,5}){0,3}:sso::[0-9]{12}:trustedTokenIssuer/(sso)?ins-[a-zA-Z0-9.-]{16}/tti-[a-f0-9]{8}-[a-f0-9]{4}-[a-f0-9]{4}-[a-f0-9]{4}-[a-f0-9]{12}$`)

func (m grantModel) validate(d *diag.Diagnostics) {
	if m.kind() == "" {
		d.AddError("Invalid application grant", "Configure exactly one of authorization_code, jwt_bearer, refresh_token or token_exchange.")
		return
	}
	if (m.RefreshToken != nil && !*m.RefreshToken) || (m.TokenExchange != nil && !*m.TokenExchange) {
		d.AddError("Invalid grant switch", "Set refresh_token or token_exchange to true, or omit it.")
	}
	m.validateSettings(d)
}

func (m grantModel) validateSettings(d *diag.Diagnostics) {
	if m.AuthorizationCode != nil {
		uris := m.AuthorizationCode.RedirectURIs
		if len(uris) < 1 || len(uris) > 10 {
			d.AddError("Invalid redirect URIs", "Provide one to ten redirect URIs.")
		}
		for _, uri := range uris {
			if strings.TrimSpace(uri) == "" {
				d.AddError("Invalid redirect URI", "A redirect URI cannot be empty.")
				break
			}
		}
	}
	if m.JWTBearer == nil {
		return
	}
	issuers := m.JWTBearer.Issuers
	if len(issuers) < 1 || len(issuers) > 10 {
		d.AddError("Invalid issuer count", "Provide one to ten authorized token issuers.")
		return
	}
	seen := make(map[string]bool, len(issuers))
	for _, issuer := range issuers {
		if !issuerARNPattern.MatchString(issuer.ARN) {
			d.AddError("Invalid trusted token issuer ARN", "Provide an IAM Identity Center trusted token issuer ARN.")
		}
		if seen[issuer.ARN] {
			d.AddError("Repeated trusted token issuer", "Combine all audiences for each issuer in a single entry.")
		}
		seen[issuer.ARN] = true
		if len(issuer.Audiences) < 1 || len(issuer.Audiences) > 10 {
			d.AddError("Invalid audience count", "Provide one to ten audiences per trusted token issuer.")
		}
		for _, audience := range issuer.Audiences {
			if audience == "" || utf8.RuneCountInString(audience) > 512 {
				d.AddError("Invalid audience", "Each audience must contain 1 to 512 characters.")
				break
			}
		}
	}
}

func (m grantModel) kind() sdk.GrantType {
	var kind sdk.GrantType
	count := 0
	if m.AuthorizationCode != nil {
		kind = sdk.GrantTypeAuthorizationCode
		count++
	}
	if m.JWTBearer != nil {
		kind = sdk.GrantTypeJwtBearer
		count++
	}
	if m.RefreshToken != nil {
		kind = sdk.GrantTypeRefreshToken
		count++
	}
	if m.TokenExchange != nil {
		kind = sdk.GrantTypeTokenExchange
		count++
	}
	if count != 1 {
		return ""
	}
	return kind
}

func (m grantModel) expand() sdk.Grant {
	switch m.kind() {
	case sdk.GrantTypeAuthorizationCode:
		return &sdk.GrantMemberAuthorizationCode{Value: sdk.AuthorizationCodeGrant{RedirectUris: m.AuthorizationCode.RedirectURIs}}
	case sdk.GrantTypeJwtBearer:
		issuers := make([]sdk.AuthorizedTokenIssuer, len(m.JWTBearer.Issuers))
		for i, issuer := range m.JWTBearer.Issuers {
			issuers[i] = sdk.AuthorizedTokenIssuer{TrustedTokenIssuerArn: aws.String(issuer.ARN), AuthorizedAudiences: issuer.Audiences}
		}
		return &sdk.GrantMemberJwtBearer{Value: sdk.JwtBearerGrant{AuthorizedTokenIssuers: issuers}}
	case sdk.GrantTypeRefreshToken:
		return &sdk.GrantMemberRefreshToken{}
	case sdk.GrantTypeTokenExchange:
		return &sdk.GrantMemberTokenExchange{}
	default:
		return nil
	}
}

func supportedGrant(kind sdk.GrantType) bool {
	switch kind {
	case sdk.GrantTypeAuthorizationCode, sdk.GrantTypeJwtBearer, sdk.GrantTypeRefreshToken, sdk.GrantTypeTokenExchange:
		return true
	default:
		return false
	}
}

// AWS returns arrays for Terraform sets. Normalize before storing or comparing.
func grantStrings(values []string) []string {
	result := slices.Clone(values)
	slices.Sort(result)
	return slices.Compact(result)
}

func flattenGrant(kind sdk.GrantType, grant sdk.Grant, d *diag.Diagnostics) grantModel {
	var m grantModel
	switch g := grant.(type) {
	case *sdk.GrantMemberAuthorizationCode:
		m.AuthorizationCode = &authorizationCode{RedirectURIs: grantStrings(g.Value.RedirectUris)}
	case *sdk.GrantMemberJwtBearer:
		issuers := make([]tokenIssuer, len(g.Value.AuthorizedTokenIssuers))
		for i, issuer := range g.Value.AuthorizedTokenIssuers {
			issuers[i] = tokenIssuer{ARN: aws.ToString(issuer.TrustedTokenIssuerArn), Audiences: grantStrings(issuer.AuthorizedAudiences)}
		}
		m.JWTBearer = &jwtBearer{Issuers: issuers}
	case *sdk.GrantMemberRefreshToken:
		m.RefreshToken = aws.Bool(true)
	case *sdk.GrantMemberTokenExchange:
		m.TokenExchange = aws.Bool(true)
	}
	if m.kind() != kind || kind == "" {
		d.AddError("Unexpected application grant", "SSO Admin returned a missing or mismatched grant payload.")
		return m
	}
	m.validate(d)
	return m
}
