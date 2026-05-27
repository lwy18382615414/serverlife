package docker

import (
	"context"
	"testing"
)

func TestFixtureLister_List(t *testing.T) {
	t.Parallel()

	lister := NewFixtureLister()
	containers, err := lister.ListContainers(context.Background())
	if err != nil {
		t.Fatalf("failed to list containers: %v", err)
	}

	if len(containers) == 0 {
		t.Fatal("expected non-empty container list")
	}

	foundGateway := false
	for _, c := range containers {
		if len(c.Names) > 0 && c.Names[0] == "api-gateway" {
			foundGateway = true
			if c.Image != "nginx:alpine" {
				t.Errorf("expected nginx:alpine image, got %q", c.Image)
			}
			if c.State != "running" {
				t.Errorf("expected running state, got %q", c.State)
			}
		}
	}

	if !foundGateway {
		t.Error("expected to find api-gateway container")
	}
}

func TestFixtureLister_Get(t *testing.T) {
	t.Parallel()

	lister := NewFixtureLister()
	containers, err := lister.ListContainers(context.Background())
	if err != nil {
		t.Fatalf("failed to list containers: %v", err)
	}

	targetID := containers[0].ID
	detail, err := lister.GetContainer(context.Background(), targetID)
	if err != nil {
		t.Fatalf("failed to get container: %v", err)
	}

	if detail.ID != targetID {
		t.Errorf("expected ID %q, got %q", targetID, detail.ID)
	}

	if detail.Command == "" {
		t.Error("expected non-empty start command")
	}
}

func TestFixtureLister_GetNotFound(t *testing.T) {
	t.Parallel()

	lister := NewFixtureLister()
	_, err := lister.GetContainer(context.Background(), "invalid-id")
	if err != ErrContainerNotFound {
		t.Fatalf("expected ErrContainerNotFound, got %v", err)
	}
}

func TestFixtureLister_Logs(t *testing.T) {
	t.Parallel()

	lister := NewFixtureLister()
	containers, err := lister.ListContainers(context.Background())
	if err != nil {
		t.Fatalf("failed to list containers: %v", err)
	}

	targetID := containers[0].ID
	logs, err := lister.GetContainerLogs(context.Background(), targetID, 3)
	if err != nil {
		t.Fatalf("failed to get container logs: %v", err)
	}

	if logs == "" {
		t.Error("expected non-empty logs output")
	}
}

func TestParseDockerLogs(t *testing.T) {
	t.Parallel()

	// 纯文本日志测试（TTY 为 true 时的输出情况）
	rawText := []byte("hello world\nline 2\n")
	parsedText := parseDockerLogs(rawText)
	if parsedText != string(rawText) {
		t.Errorf("expected raw text to remain unchanged, got %q", parsedText)
	}

	// Multiplexed 日志流测试（TTY 为 false 时的标准帧头输出：1 字节类型 + 3 字节保留 + 4 字节大小）
	frame1 := []byte{1, 0, 0, 0, 0, 0, 0, 5, 'h', 'e', 'l', 'l', 'o'}
	frame2 := []byte{2, 0, 0, 0, 0, 0, 0, 6, ' ', 'w', 'o', 'r', 'l', 'd'}
	rawMultiplexed := append(frame1, frame2...)

	parsedMultiplexed := parseDockerLogs(rawMultiplexed)
	expected := "hello world"
	if parsedMultiplexed != expected {
		t.Errorf("expected parsed multiplexed logs %q, got %q", expected, parsedMultiplexed)
	}
}

func TestFixtureLister_Mutations(t *testing.T) {
	t.Parallel()

	lister := NewFixtureLister()
	containers, err := lister.ListContainers(context.Background())
	if err != nil {
		t.Fatalf("failed to list containers: %v", err)
	}
	targetID := containers[0].ID

	// Test Stop
	err = lister.StopContainer(context.Background(), targetID)
	if err != nil {
		t.Fatalf("failed to stop container: %v", err)
	}
	detail, _ := lister.GetContainer(context.Background(), targetID)
	if detail.State != "exited" {
		t.Errorf("expected state exited, got %q", detail.State)
	}

	// Test Start
	err = lister.StartContainer(context.Background(), targetID)
	if err != nil {
		t.Fatalf("failed to start container: %v", err)
	}
	detail, _ = lister.GetContainer(context.Background(), targetID)
	if detail.State != "running" {
		t.Errorf("expected state running, got %q", detail.State)
	}

	// Test Restart
	detail, _ = lister.GetContainer(context.Background(), targetID)
	initialRestartCount := detail.RestartCount

	err = lister.RestartContainer(context.Background(), targetID)
	if err != nil {
		t.Fatalf("failed to restart container: %v", err)
	}
	detail, _ = lister.GetContainer(context.Background(), targetID)
	if detail.RestartCount != initialRestartCount + 1 {
		t.Errorf("expected restart count %d, got %d", initialRestartCount + 1, detail.RestartCount)
	}

	// Test Delete
	err = lister.DeleteContainer(context.Background(), targetID)
	if err != nil {
		t.Fatalf("failed to delete container: %v", err)
	}
	_, err = lister.GetContainer(context.Background(), targetID)
	if err != ErrContainerNotFound {
		t.Errorf("expected ErrContainerNotFound, got %v", err)
	}
}
