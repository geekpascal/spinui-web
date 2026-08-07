package server

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"strings"
	"time"

	"spinui/internal/assess"
)

type hyperhatExchangeResponse struct {
	AssessmentID string `json:"assessmentId"`
	ChallengeID  string `json:"challengeId"`
	UserID       string `json:"userId"`
	Title        string `json:"title"`
	ReturnURL    string `json:"returnUrl"`
	Error        string `json:"error"`
}

type hyperhatCompleteResponse struct {
	OK           bool   `json:"ok"`
	AssessmentID string `json:"assessmentId"`
	ReturnURL    string `json:"returnUrl"`
	Error        string `json:"error"`
}

func hyperhatAppURL() string {
	return strings.TrimRight(strings.TrimSpace(os.Getenv("HYPERHAT_APP_URL")), "/")
}

func hyperhatStudioSecret() string {
	return strings.TrimSpace(os.Getenv("STUDIO_INTEGRATION_SECRET"))
}

func hyperhatConfigured() bool {
	return hyperhatAppURL() != "" && hyperhatStudioSecret() != ""
}

func hyperhatPOST(path string, body any, dest any) error {
	base := hyperhatAppURL()
	secret := hyperhatStudioSecret()
	if base == "" || secret == "" {
		return fmt.Errorf("hyperhat.com integration is not configured")
	}

	raw, err := json.Marshal(body)
	if err != nil {
		return err
	}

	req, err := http.NewRequest(http.MethodPost, base+path, bytes.NewReader(raw))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-Studio-Secret", secret)
	req.Header.Set("Accept", "application/json")

	client := &http.Client{Timeout: 15 * time.Second}
	res, err := client.Do(req)
	if err != nil {
		return err
	}
	defer res.Body.Close()

	respBody, err := io.ReadAll(io.LimitReader(res.Body, 1<<20))
	if err != nil {
		return err
	}
	if res.StatusCode < 200 || res.StatusCode >= 300 {
		var errPayload struct {
			Error string `json:"error"`
		}
		_ = json.Unmarshal(respBody, &errPayload)
		if errPayload.Error != "" {
			return fmt.Errorf("%s", errPayload.Error)
		}
		return fmt.Errorf("hyperhat.com returned HTTP %d", res.StatusCode)
	}
	if dest == nil {
		return nil
	}
	return json.Unmarshal(respBody, dest)
}

func exchangeHyperhatToken(token, studioSessionID string) (*hyperhatExchangeResponse, error) {
	var out hyperhatExchangeResponse
	err := hyperhatPOST("/api/studio/exchange", map[string]string{
		"token":           token,
		"studioSessionId": studioSessionID,
	}, &out)
	if err != nil {
		return nil, err
	}
	if out.AssessmentID == "" || out.ChallengeID == "" {
		return nil, fmt.Errorf("invalid exchange response from hyperhat.com")
	}
	return &out, nil
}

func notifyHyperhatComplete(run *assess.Run, score *assess.Score) (string, error) {
	if run == nil || run.ExternalAssessmentID == "" || !hyperhatConfigured() {
		return "", nil
	}
	var out hyperhatCompleteResponse
	err := hyperhatPOST("/api/studio/complete", map[string]any{
		"assessmentId":    run.ExternalAssessmentID,
		"studioRunId":     run.ID,
		"studioSessionId": run.SessionID,
		"score":           score,
	}, &out)
	if err != nil {
		return "", err
	}
	if out.ReturnURL != "" {
		return out.ReturnURL, nil
	}
	return run.ExternalReturnURL, nil
}
