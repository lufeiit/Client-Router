package controller

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestClientUsesBearerSecretAndReturnsGroups(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		if request.Header.Get("Authorization") != "Bearer private-secret" {
			writer.WriteHeader(http.StatusUnauthorized)
			return
		}
		switch request.URL.Path {
		case "/version":
			_, _ = writer.Write([]byte(`{"version":"1.10.0"}`))
		case "/proxies":
			_, _ = writer.Write([]byte(`{"proxies":{"PROXY":{"type":"Selector","now":"Node A","all":["Node A","Node B"]},"Node A":{"type":"LFExp"}}}`))
		default:
			writer.WriteHeader(http.StatusNotFound)
		}
	}))
	defer server.Close()
	client := &Client{Address: server.URL[len("http://"):], Secret: "private-secret", HTTP: server.Client()}
	status := client.Status(context.Background())
	if !status.Reachable || status.Version != "1.10.0" {
		t.Fatalf("Status() = %#v", status)
	}
	groups, err := client.Groups(context.Background())
	if err != nil || len(groups) != 1 || groups[0].Name != "PROXY" {
		t.Fatalf("Groups() = %#v, %v", groups, err)
	}
}
