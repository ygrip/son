package app

import "testing"

func TestProjectCandidateUsesDirectoryWhenUnspecified(t *testing.T) {
	candidate, discovered := projectCandidate("/work/demo-project", "")
	if !discovered || candidate != "demo-project" {
		t.Fatalf("candidate=%q discovered=%v", candidate, discovered)
	}
	candidate, discovered = projectCandidate("/work/demo-project", "com.example.demo:demo-project")
	if discovered || candidate != "com.example.demo:demo-project" {
		t.Fatalf("candidate=%q discovered=%v", candidate, discovered)
	}
}
