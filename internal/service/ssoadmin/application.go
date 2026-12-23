// Package ssoadmin manages IAM Identity Center application settings.
package ssoadmin

import (
	"context"
	"errors"
	"fmt"
	"regexp"

	"github.com/aws/aws-sdk-go-v2/service/ssoadmin/types"
	"github.com/aws/smithy-go"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
)

var applicationARNPattern = regexp.MustCompile(`^arn:aws(-[a-z]{1,5}){0,3}:sso::[0-9]{12}:application/(sso)?ins-[a-zA-Z0-9.-]{16}/apl-[a-zA-Z0-9]{16}$`)

type applicationARNValidator struct{}

func (applicationARNValidator) Description(context.Context) string {
	return "Must be an IAM Identity Center application ARN."
}

func (v applicationARNValidator) MarkdownDescription(ctx context.Context) string {
	return v.Description(ctx)
}

func (v applicationARNValidator) ValidateString(ctx context.Context, req validator.StringRequest, resp *validator.StringResponse) {
	if !req.ConfigValue.IsUnknown() && !req.ConfigValue.IsNull() && !applicationARNPattern.MatchString(req.ConfigValue.ValueString()) {
		resp.Diagnostics.AddAttributeError(req.Path, "Invalid application ARN", v.Description(ctx))
	}
}

func applicationARNAttribute() schema.StringAttribute {
	return schema.StringAttribute{
		Required:            true,
		MarkdownDescription: "IAM Identity Center application ARN. Changing this ARN replaces the resource.",
		Validators:          []validator.String{applicationARNValidator{}},
		PlanModifiers:       []planmodifier.String{stringplanmodifier.RequiresReplace()},
	}
}

func isNotFound(err error) bool {
	var missing *types.ResourceNotFoundException
	return errors.As(err, &missing)
}

func addAPIError(d *diag.Diagnostics, operation string, err error) {
	detail := "Check the configured region, AWS credentials and network connectivity."
	var api smithy.APIError
	if errors.As(err, &api) {
		detail = fmt.Sprintf("IAM Identity Center returned %s. Check the application, its configuration and the caller's permissions.", api.ErrorCode())
	}
	d.AddError("SSO Admin "+operation+" failed", detail)
}
