// SPDX-License-Identifier: Apache-2.0

package httpapi

import (
	"context"
	"net/http"

	"github.com/sonphfs/excubitorhq/internal/auth"
	"github.com/sonphfs/excubitorhq/internal/httpapi/gen"
)

// permissions holds x-permission of every operation in api/openapi.yaml. A
// test compares the two. An operation that is missing here is closed.
var permissions = map[string]auth.Permission{
	"CreateSession":          auth.Public,
	"GetSession":             auth.SignedIn,
	"DeleteSession":          auth.SignedIn,
	"ChangePassword":         auth.SignedIn,
	"ListApiTokens":          auth.SignedIn,
	"CreateSlackLinkCode":    auth.SignedIn,
	"CreateTelegramLinkCode": auth.SignedIn,
	"CreateApiToken":         auth.SignedIn,
	"DeleteApiToken":         auth.SignedIn,
	"ListServiceTokens":      auth.AdminOnly,
	"CreateServiceToken":     auth.AdminOnly,
	"DeleteServiceToken":     auth.AdminOnly,
	"ListTeams":              auth.SignedIn,
	"CreateTeam":             auth.AdminOnly,
	"GetTeam":                auth.SignedIn,
	"UpdateTeam":             auth.AdminOnly,
	"DeleteTeam":             auth.AdminOnly,
	"ListUsers":              auth.SignedIn,
	"CreateUser":             auth.AdminOnly,
	"GetUser":                auth.SignedIn,
	"UpdateUser":             auth.SelfOrAdmin,
	"DeleteUser":             auth.AdminOnly,
	"ListContactMethods":     auth.SelfOrAdmin,
	"CreateContactMethod":    auth.SelfOrAdmin,
	"DeleteContactMethod":    auth.SelfOrAdmin,
	"ListTeamMembers":        auth.SignedIn,
	"PutTeamMember":          auth.AdminOnly,
	"DeleteTeamMember":       auth.AdminOnly,
	"ListServices":           auth.SignedIn,
	"CreateService":          auth.AdminOnly,
	"GetService":             auth.SignedIn,
	"UpdateService":          auth.AdminOnly,
	"DeleteService":          auth.AdminOnly,
	"ListChatChannels":       auth.SignedIn,
	"CreateChatChannel":      auth.AdminOnly,
	"GetChatChannel":         auth.SignedIn,
	"UpdateChatChannel":      auth.AdminOnly,
	"DeleteChatChannel":      auth.AdminOnly,
	"ListEscalationPolicies": auth.SignedIn,
	"CreateEscalationPolicy": auth.AdminOnly,
	"GetEscalationPolicy":    auth.SignedIn,
	"UpdateEscalationPolicy": auth.AdminOnly,
	"DeleteEscalationPolicy": auth.AdminOnly,
	"ListSchedules":          auth.SignedIn,
	"CreateSchedule":         auth.AdminOnly,
	"GetSchedule":            auth.SignedIn,
	"UpdateSchedule":         auth.AdminOnly,
	"DeleteSchedule":         auth.AdminOnly,
	"ListOverrides":          auth.SignedIn,
	"CreateOverride":         auth.SignedIn,
	"DeleteOverride":         auth.SignedIn,
	"GetOnCall":              auth.SignedIn,
	"ListIntegrations":       auth.SignedIn,
	"CreateIntegration":      auth.AdminOnly,
	"GetIntegration":         auth.SignedIn,
	"UpdateIntegration":      auth.AdminOnly,
	"DeleteIntegration":      auth.AdminOnly,
	"ListIntegrationTokens":  auth.AdminOnly,
	"CreateIntegrationToken": auth.AdminOnly,
	"DeleteIntegrationToken": auth.AdminOnly,
	"ListUnmappableEvents":   auth.AdminOnly,
	"GetUnmappableEvent":     auth.AdminOnly,
	"TestMapping":            auth.SignedIn,
	"PreviewAlert":           auth.SignedIn,
	"ApplyConfiguration":     auth.AdminOnly,
}

// ofAUser lists the operations about the person who calls. A service token
// stands for none. The others of this kind ask for a session.
var ofAUser = map[string]bool{
	"ListApiTokens":  true,
	"DeleteApiToken": true,
	"ChangePassword": true,
}

// authorize runs before every handler and asks the policy.
func authorize(next gen.StrictHandlerFunc, operation string) gen.StrictHandlerFunc {
	return func(ctx context.Context, w http.ResponseWriter, r *http.Request, request any) (any, error) {
		caller, _ := ctx.Value(callerKey).(Caller) // none in a sign-in
		if !auth.Allowed(permissions[operation], caller.Role, caller.id(), ownerOf(request)) {
			return nil, forbidden(ctx)
		}
		if !auth.InScope(caller.scope, !safe(r.Method) && !changesNothing[operation]) {
			return nil, newProblem(ctx, http.StatusForbidden, "read_only_token", "This API token can only read.")
		}
		if ofAUser[operation] && caller.UserID == "" {
			return nil, newProblem(ctx, http.StatusForbidden, "user_required", "This is about the person who calls, and a service token is none.")
		}
		return next(ctx, w, r, request)
	}
}

func forbidden(ctx context.Context) error {
	return newProblem(ctx, http.StatusForbidden, "forbidden", "Your role does not allow this.")
}

// ownerOf returns the user that a request is about, for SelfOrAdmin.
func ownerOf(request any) string {
	switch r := request.(type) {
	case gen.UpdateUserRequestObject:
		return r.UserId.String()
	case gen.ListContactMethodsRequestObject:
		return r.UserId.String()
	case gen.CreateContactMethodRequestObject:
		return r.UserId.String()
	case gen.DeleteContactMethodRequestObject:
		return r.UserId.String()
	default:
		return ""
	}
}
