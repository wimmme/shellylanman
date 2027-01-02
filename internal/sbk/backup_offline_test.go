package sbk

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/wimmme/shellylanman/internal/shelly"
	"github.com/wimmme/shellylanman/internal/sim"
)

// A section not every model has may be missing, but the device dropping off
// line while it is read must fail the backup: otherwise the file is saved as
// complete without the schedules, KVS, scripts or virtual components.
func TestBackupFailsWhenTheDeviceDropsDuringAnOptionalSection(t *testing.T) {
	over := map[string]string{
		"rpc_Shelly.GetDeviceInfo.json": `{"name":"Test","id":"shellyplus1-aabbcc000001","mac":"AABBCC000001","model":"SNSW-001X16EU","gen":2,"app":"Plus1","ver":"1.7.5","auth_en":false,"profile":null}`,
		"rpc_Script.List.json":          `{"scripts":[]}`,
		"rpc_Schedule.List.json":        `{"jobs":[]}`,
		"rpc_KVS.GetMany.json":          `{"items":[],"offset":0,"total":0}`,
		"rpc_Shelly.GetComponents.json": `{"components":[],"offset":0,"total":0}`,
	}
	for _, method := range []string{"Schedule.List", "KVS.GetMany", "Script.List", "Shelly.GetComponents"} {
		t.Run(method, func(t *testing.T) {
			sd, err := sim.New(simDir(t, "gen2/Plus1", over))
			if err != nil {
				t.Fatal(err)
			}
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.URL.Path == "/rpc/"+method {
					c, _, err := w.(http.Hijacker).Hijack()
					if err == nil {
						c.Close() // the connection drops: no answer at all
					}
					return
				}
				sd.ServeHTTP(w, r)
			}))
			t.Cleanup(srv.Close)
			d := &Device{Conn: shelly.NewClient().Conn(strings.TrimPrefix(srv.URL, "http://"), false), Gen: "2", TypeID: "Plus1", App: "Plus1",
				Model: "SNSW-001X16EU", Hostname: "shellyplus1-aabbcc000001", MAC: "AABBCC000001"}
			if _, _, err := Backup(context.Background(), d); !shelly.IsOffline(err) {
				t.Fatalf("backup with %s unanswered: err %v, want off line", method, err)
			}
		})
	}
	// The device refusing a method (a model without it) still gives a backup.
	t.Run("refused", func(t *testing.T) {
		_, d := plus1(t, map[string]string{"_behaviour.json": `{"/rpc/Schedule.List":{"status":404},"/rpc/Shelly.GetComponents?dynamic_only=true":{"status":404}}`})
		data, _, err := Backup(context.Background(), d)
		if err != nil {
			t.Fatalf("backup: %v", err)
		}
		f, err := Read(data)
		if err != nil {
			t.Fatal(err)
		}
		if f["Schedule.List.json"].Exists() || !f["Webhook.List.json"].Exists() {
			t.Fatalf("sections %v", f)
		}
	})
}
