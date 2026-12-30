package tunnel

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"time"
)

const olmDialTimeout = 2 * time.Second

// OLMRunning reports whether a tunnel is up, including one that an earlier
// manager process started.
func OLMRunning() bool {
	ctx, cancel := context.WithTimeout(context.Background(), olmDialTimeout)
	defer cancel()
	conn, err := dialOLM(ctx)
	if err != nil {
		return false
	}
	_ = conn.Close()
	return true
}

// UpdatePostures replaces the device posture the running tunnel reports to the
// server with its next ping.
func UpdatePostures(postures map[string]any) error {
	body, err := json.Marshal(map[string]any{"postures": postures})
	if err != nil {
		return err
	}
	client, err := createOLMHTTPClient()
	if err != nil {
		return err
	}
	defer client.CloseIdleConnections()
	req, err := http.NewRequest(http.MethodPut, "http://localhost/metadata", bytes.NewReader(body))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")
	resp, err := client.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		message, _ := io.ReadAll(resp.Body)
		return fmt.Errorf("OLM API returned status %d: %s", resp.StatusCode, message)
	}
	return nil
}
