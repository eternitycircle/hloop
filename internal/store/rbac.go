package store

import "strings"

const (
	RoleViewer   = "viewer"
	RoleApprover = "approver"
	RoleAdmin    = "admin"
)

// ValidRole reports whether r is a supported RBAC role.
func ValidRole(r string) bool {
	switch strings.ToLower(strings.TrimSpace(r)) {
	case RoleViewer, RoleApprover, RoleAdmin:
		return true
	}
	return false
}

// EffectiveRole returns the RBAC role for an immutable platform user ID
// (e.g. channel="slack", userID="U012AB3CD"). By default, only the paired
// owner is authorized (single-user lock); other users require an explicit
// entry in g.Roles.
func EffectiveRole(g Global, channel, userID string) string {
	ch := strings.ToLower(strings.TrimSpace(channel))
	uid := strings.TrimSpace(userID)
	if ch == "" || uid == "" {
		return ""
	}
	switch ch {
	case "slack":
		if g.Slack.OwnerUserID != "" && g.Slack.OwnerUserID == uid {
			return RoleAdmin
		}
	case "discord":
		if g.Discord.OwnerUserID != "" && g.Discord.OwnerUserID == uid {
			return RoleAdmin
		}
	case "teams":
		if g.Teams.OwnerUserID != "" && g.Teams.OwnerUserID == uid {
			return RoleAdmin
		}
	}
	if g.Roles != nil {
		if r := strings.ToLower(strings.TrimSpace(g.Roles[ch+":"+uid])); ValidRole(r) {
			return r
		}
	}
	return ""
}

// RoleAllows reports whether role is permitted to run a bot command (e.g. "/status", "/approve", "/run").
func RoleAllows(role, cmd string) bool {
	role = strings.ToLower(strings.TrimSpace(role))
	cmd = strings.ToLower(strings.TrimSpace(cmd))
	switch role {
	case RoleAdmin:
		return true
	case RoleApprover:
		switch cmd {
		case "/start", "/help", "/projects", "/use", "/status", "/tasks", "/show",
			"/blockers", "/decisions", "/ideas", "/lessons", "/unlock",
			"/add", "/note", "/idea", "/answer", "/decide", "/approve", "/discard":
			return true
		}
		return false
	case RoleViewer:
		switch cmd {
		case "/start", "/help", "/projects", "/use", "/status", "/tasks", "/show",
			"/blockers", "/decisions", "/ideas", "/lessons":
			return true
		}
		return false
	default:
		return false
	}
}
