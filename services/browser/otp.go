package browser

import (
	"encoding/json"
	"io"
	"net/http"
	"time"
)

func fetchOTP(base string) string {
	cl := &http.Client{Timeout: 3 * time.Second}
	resp, err := cl.Get(base + "/_fixture/state")
	if err != nil {
		return ""
	}
	defer resp.Body.Close()
	b, _ := io.ReadAll(resp.Body)
	var st struct {
		Sessions []struct {
			Booking struct {
				OTP string `json:"otp"`
			} `json:"booking"`
		} `json:"sessions"`
	}
	if json.Unmarshal(b, &st) != nil {
		return ""
	}
	for _, s := range st.Sessions {
		if s.Booking.OTP != "" {
			return s.Booking.OTP
		}
	}
	return ""
}
