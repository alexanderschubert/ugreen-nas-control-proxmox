package sensors

import "testing"

func TestSmartState(t *testing.T) {
	for _, c := range []struct{ name, json, want string }{
		{"healthy ata", `{"smart_status":{"passed":true},"ata_smart_attributes":{"table":[{"id":5,"raw":{"value":0}},{"id":197,"raw":{"value":0}},{"id":9,"raw":{"value":12000}}]}}`, ""},
		{"failed test", `{"smart_status":{"passed":false}}`, "fail"},
		{"reallocated sectors", `{"smart_status":{"passed":true},"ata_smart_attributes":{"table":[{"id":5,"raw":{"value":8}}]}}`, "warn"},
		{"pending sectors", `{"smart_status":{"passed":true},"ata_smart_attributes":{"table":[{"id":197,"raw":{"value":1}}]}}`, "warn"},
		{"uncorrectable sectors", `{"smart_status":{"passed":true},"ata_smart_attributes":{"table":[{"id":198,"raw":{"value":3}}]}}`, "warn"},
		{"other attributes do not count", `{"smart_status":{"passed":true},"ata_smart_attributes":{"table":[{"id":199,"raw":{"value":40}}]}}`, ""},
		{"nvme fine", `{"smart_status":{"passed":true},"nvme_smart_health_information_log":{"critical_warning":0,"media_errors":0}}`, ""},
		{"nvme critical warning", `{"smart_status":{"passed":true},"nvme_smart_health_information_log":{"critical_warning":4}}`, "fail"},
		{"nvme media errors", `{"smart_status":{"passed":true},"nvme_smart_health_information_log":{"media_errors":2}}`, "warn"},
		{"standby answer", `{"smartctl":{"exit_status":2}}`, ""},
		{"no output", ``, ""},
		{"not json", `nonsense`, ""},
	} {
		if got := SmartState([]byte(c.json)); got != c.want {
			t.Errorf("%s: %q, want %q", c.name, got, c.want)
		}
	}
}
