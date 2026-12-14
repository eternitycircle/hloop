package store

import "testing"

func TestRBACSingleUserDefaultAndRoles(t *testing.T) {
	g := Global{
		Slack: SlackCfg{OwnerUserID: "U_OWNER"},
		Roles: map[string]string{
			"slack:U_VIEWER":   RoleViewer,
			"slack:U_APPROVER": RoleApprover,
		},
	}

	if r := EffectiveRole(g, "slack", "U_OWNER"); r != RoleAdmin {
		t.Fatalf("expected owner to be admin, got %q", r)
	}
	if r := EffectiveRole(g, "slack", "U_STRANGER"); r != "" {
		t.Fatalf("expected stranger to be denied, got %q", r)
	}
	if !RoleAllows(EffectiveRole(g, "slack", "U_VIEWER"), "/status") {
		t.Fatal("viewer should be allowed /status")
	}
	if RoleAllows(EffectiveRole(g, "slack", "U_VIEWER"), "/approve") {
		t.Fatal("viewer must not be allowed /approve")
	}
	if !RoleAllows(EffectiveRole(g, "slack", "U_APPROVER"), "/approve") {
		t.Fatal("approver should be allowed /approve")
	}
	if RoleAllows(EffectiveRole(g, "slack", "U_APPROVER"), "/run") {
		t.Fatal("approver must not be allowed /run")
	}
	if !RoleAllows(EffectiveRole(g, "slack", "U_OWNER"), "/run") {
		t.Fatal("admin should be allowed /run")
	}
}
