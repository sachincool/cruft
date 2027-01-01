package container

import (
	"context"
	"testing"
)

func TestAnonymousVolumeBytes(t *testing.T) {
	got, err := anonymousVolumeBytes([]byte(`[
		{"Name":"a1","Size":"1.5GB","Links":"0","Labels":"com.docker.volume.anonymous="},
		{"Name":"pgdata","Size":"9GB","Links":"0","Labels":""},
		{"Name":"b2","Size":"2GB","Links":"1","Labels":"com.docker.volume.anonymous="}]`))
	if err != nil || got != 1_500_000_000 {
		t.Fatalf("got %d, %v; want only the unused anonymous volume", got, err)
	}
}

func TestRemoteDockerIsNotCleaned(t *testing.T) {
	t.Setenv("DOCKER_HOST", "ssh://prod.example.com")
	if localDockerReady(context.Background()) {
		t.Fatal("a remote docker host must never be pruned")
	}
}
