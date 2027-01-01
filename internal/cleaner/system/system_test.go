package system

import (
	"slices"
	"testing"
)

func TestSimulatorDirs(t *testing.T) {
	got, err := simulatorDirs([]byte(`{"devices":{"iOS-17":[{"dataPath":"/D/U1/data","isAvailable":false}],"iOS-18":[]}}`))
	if err != nil || !slices.Equal(got, []string{"/D/U1"}) {
		t.Fatalf("got %v, %v", got, err)
	}
}
