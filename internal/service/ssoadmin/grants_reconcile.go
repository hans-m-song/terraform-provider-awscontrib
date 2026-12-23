package ssoadmin

import (
	"context"
	"reflect"
	"slices"
	"strings"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/service/ssoadmin"
	sdk "github.com/aws/aws-sdk-go-v2/service/ssoadmin/types"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/tfsdk"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

// Each map entry is a single grant, using the same union mapping as the singular resource.
type grantSet map[sdk.GrantType]grantModel

var grantOrder = []sdk.GrantType{sdk.GrantTypeAuthorizationCode, sdk.GrantTypeJwtBearer, sdk.GrantTypeTokenExchange, sdk.GrantTypeRefreshToken}

func (m grantModel) grants() grantSet {
	result := grantSet{}
	if m.AuthorizationCode != nil {
		result[sdk.GrantTypeAuthorizationCode] = grantModel{AuthorizationCode: m.AuthorizationCode}
	}
	if m.JWTBearer != nil {
		result[sdk.GrantTypeJwtBearer] = grantModel{JWTBearer: m.JWTBearer}
	}
	if aws.ToBool(m.RefreshToken) {
		result[sdk.GrantTypeRefreshToken] = grantModel{RefreshToken: aws.Bool(true)}
	}
	if aws.ToBool(m.TokenExchange) {
		result[sdk.GrantTypeTokenExchange] = grantModel{TokenExchange: aws.Bool(true)}
	}
	return result
}

func (set grantSet) model(arn types.String) grantModel {
	_, refresh := set[sdk.GrantTypeRefreshToken]
	_, exchange := set[sdk.GrantTypeTokenExchange]
	return grantModel{
		ARN:               arn,
		AuthorizationCode: set[sdk.GrantTypeAuthorizationCode].AuthorizationCode,
		JWTBearer:         set[sdk.GrantTypeJwtBearer].JWTBearer,
		RefreshToken:      aws.Bool(refresh),
		TokenExchange:     aws.Bool(exchange),
	}
}

// Terraform sets and AWS arrays may present identical grants in different orders.
func (set grantSet) sortValues() {
	if code := set[sdk.GrantTypeAuthorizationCode].AuthorizationCode; code != nil {
		slices.Sort(code.RedirectURIs)
	}
	if jwt := set[sdk.GrantTypeJwtBearer].JWTBearer; jwt != nil {
		slices.SortFunc(jwt.Issuers, func(a, b tokenIssuer) int { return strings.Compare(a.ARN, b.ARN) })
		for _, issuer := range jwt.Issuers {
			slices.Sort(issuer.Audiences)
		}
	}
}

func (r *applicationGrantsResource) list(ctx context.Context, arn types.String, d *diag.Diagnostics) (grantSet, bool) {
	result := grantSet{}
	input := &ssoadmin.ListApplicationGrantsInput{ApplicationArn: arn.ValueStringPointer()}
	seen := map[string]bool{}
	for {
		out, err := r.client.ListApplicationGrants(ctx, input)
		if isNotFound(err) && input.NextToken == nil {
			return nil, false
		}
		if err != nil {
			addAPIError(d, "ListApplicationGrants", err)
			return nil, false
		}
		if out == nil || out.Grants == nil {
			d.AddError("Incomplete application grants", "ListApplicationGrants omitted the grant list. No changes were attempted.")
			return nil, false
		}
		for _, item := range out.Grants {
			if _, exists := result[item.GrantType]; exists {
				d.AddError("Duplicate application grant", "ListApplicationGrants returned a grant type more than once.")
				return nil, false
			}
			m := flattenGrant(item.GrantType, item.Grant, d)
			if d.HasError() {
				return nil, false
			}
			result[item.GrantType] = m
		}
		token := aws.ToString(out.NextToken)
		if token == "" {
			return result, true
		}
		if seen[token] {
			d.AddError("Incomplete application grants", "ListApplicationGrants repeated a pagination token.")
			return nil, false
		}
		seen[token] = true
		input.NextToken = out.NextToken
	}
}

func (r *applicationGrantsResource) reconcile(ctx context.Context, arn types.String, prior, current, desired grantSet, state *tfsdk.State, d *diag.Diagnostics) {
	prior.sortValues()
	current.sortValues()
	desired.sortValues()
	// Reject unreviewed changes before the first write, including on destroy.
	for _, kind := range grantOrder {
		if !reflect.DeepEqual(current[kind], prior[kind]) && !reflect.DeepEqual(current[kind], desired[kind]) {
			d.AddError("Application grants changed since planning", "Refresh and review a new plan before replacing or deleting grants changed outside this operation.")
			return
		}
	}
	// Put changed grants before removing obsolete ones. Keep acknowledged progress
	// if AWS rejects a later operation.
	changed := false
	defer func() {
		if changed && d.HasError() {
			d.Append(state.Set(ctx, current.model(arn))...)
		}
	}()
	for _, kind := range grantOrder {
		next, ok := desired[kind]
		if !ok || reflect.DeepEqual(current[kind], next) {
			continue
		}
		_, err := r.client.PutApplicationGrant(ctx, &ssoadmin.PutApplicationGrantInput{ApplicationArn: arn.ValueStringPointer(), GrantType: kind, Grant: next.expand()})
		if err != nil {
			addAPIError(d, "PutApplicationGrant ("+string(kind)+")", err)
			return
		}
		current[kind] = next
		changed = true
	}
	for _, kind := range slices.Backward(grantOrder) {
		if _, keep := desired[kind]; keep {
			continue
		}
		if _, exists := current[kind]; !exists {
			continue
		}
		_, err := r.client.DeleteApplicationGrant(ctx, &ssoadmin.DeleteApplicationGrantInput{ApplicationArn: arn.ValueStringPointer(), GrantType: kind})
		if err != nil && !isNotFound(err) {
			addAPIError(d, "DeleteApplicationGrant ("+string(kind)+")", err)
			return
		}
		delete(current, kind)
		changed = true
	}
}
