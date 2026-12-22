package main

import (
	"bufio"
	"context"
	"fmt"
	"io"
	"net"
	"net/http"
	"time"
)

const (
	healthcheckCommand = "healthcheck"
	healthcheckTimeout = 3 * time.Second
	healthPort         = "8080"
)

func healthcheckTarget() string {
	return "http://" + net.JoinHostPort("127.0.0.1", healthPort) + "/health"
}

func runHealthcheckCommand(ctx context.Context, stdout, stderr io.Writer) int {
	ctx, cancel := context.WithTimeout(ctx, healthcheckTimeout)
	defer cancel()
	return runHealthcheck(ctx, healthcheckTarget(), stdout, stderr)
}

func runHealthcheck(ctx context.Context, target string, stdout, stderr io.Writer) int {
	status, err := getStatus(ctx, target)
	if err != nil {
		return healthcheckFailure(stderr, err)
	}
	if status != http.StatusOK {
		return healthcheckFailure(stderr, fmt.Errorf("unhealthy: status %d", status))
	}
	if err := writeAll(stdout, "healthcheck: ok\n"); err != nil {
		return healthcheckFailure(stderr, err)
	}
	return 0
}

func getStatus(ctx context.Context, target string) (int, error) {
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, target, nil)
	if err != nil {
		return 0, fmt.Errorf("build the request: %w", err)
	}
	conn, err := (&net.Dialer{}).DialContext(ctx, "tcp", request.URL.Host)
	if err != nil {
		return 0, fmt.Errorf("connect to the health endpoint: %w", err)
	}
	defer closeQuietly(conn)
	stop := context.AfterFunc(ctx, func() { closeQuietly(conn) })
	defer stop()
	request.Close = true
	if err := request.Write(conn); err != nil {
		return 0, fmt.Errorf("send the request: %w", err)
	}
	response, err := http.ReadResponse(bufio.NewReader(conn), request)
	if err != nil {
		return 0, fmt.Errorf("read the answer: %w", err)
	}
	if err := response.Body.Close(); err != nil {
		return 0, fmt.Errorf("close the answer: %w", err)
	}
	return response.StatusCode, nil
}

func closeQuietly(c io.Closer) {
	if err := c.Close(); err != nil {
		return
	}
}

func healthcheckFailure(stderr io.Writer, err error) int {
	if writeErr := writeAll(stderr, fmt.Sprintf("healthcheck: %v\n", err)); writeErr != nil {
		return 1
	}
	return 1
}
