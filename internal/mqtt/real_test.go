package mqtt

import (
	"context"
	"os"
	"strconv"
	"testing"
	"time"
)

// TestRealBroker runs against a broker that you start yourself: MQTT_TEST_PORT=18830 MQTT_TEST_USER=nas MQTT_TEST_PASS=... go test -run RealBroker
func TestRealBroker(t *testing.T) {
	port, _ := strconv.Atoi(os.Getenv("MQTT_TEST_PORT"))
	if port == 0 {
		t.Skip("no broker given in MQTT_TEST_PORT")
	}
	s := Settings{Host: "127.0.0.1", Port: port, User: os.Getenv("MQTT_TEST_USER"), Pass: os.Getenv("MQTT_TEST_PASS"), Name: "realtest", Interval: 2}
	if err := Test(s); err != nil {
		t.Fatalf("test connection: %v", err)
	}
	bad := s
	bad.Pass = "falsch"
	if err := Test(bad); err == nil {
		t.Fatal("a wrong password was accepted")
	}
	p := &Publisher{Get: func() (bool, Settings) { return true, s }, State: func() any { return map[string]any{"model": "DXP2800", "cpu_c": 50} }}
	ctx, cancel := context.WithTimeout(context.Background(), 7*time.Second)
	defer cancel()
	p.Run(ctx)
}
