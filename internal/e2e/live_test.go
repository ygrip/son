package e2e

import (
	"os"
	"testing"
)

func TestLiveServerAndCloudPrerequisites(t *testing.T) {
	if os.Getenv("SON_E2E") != "1" {
		t.Skip("set SON_E2E=1 plus SONAR_HOST_URL, SONAR_TOKEN, SONAR_PROJECT_KEY, SON_E2E_TARGET, and SONAR_ORGANIZATION for Cloud")
	}
	for _, key := range []string{"SONAR_HOST_URL", "SONAR_TOKEN", "SONAR_PROJECT_KEY", "SON_E2E_TARGET"} {
		if os.Getenv(key) == "" {
			t.Fatalf("%s is required for live E2E", key)
		}
	}
}
