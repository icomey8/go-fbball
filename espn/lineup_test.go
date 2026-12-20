package espn

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"reflect"
	"testing"
)

func TestMoveLineupPostsOneTransactionWithEveryMove(t *testing.T) {
	var method, path, contentType string
	var cookies []*http.Cookie
	var body map[string]any
	c := serverClient(t, func(w http.ResponseWriter, r *http.Request) {
		method, path, contentType, cookies = r.Method, r.URL.Path, r.Header.Get("Content-Type"), r.Cookies()
		b, _ := io.ReadAll(r.Body)
		if err := json.Unmarshal(b, &body); err != nil {
			t.Errorf("body is not JSON: %s", b)
		}
		w.Write([]byte(`{"status":"EXECUTED","id":"abc"}`))
	})
	err := c.MoveLineup(context.Background(), 4, 62, []LineupMove{
		{PlayerID: 3102530, FromSlot: 11, ToSlot: 12},
		{PlayerID: 4277905, FromSlot: 12, ToSlot: 11},
	})
	if err != nil {
		t.Fatal(err)
	}

	if method != http.MethodPost {
		t.Errorf("method = %s, want POST", method)
	}
	if want := "/seasons/2027/segments/0/leagues/123/transactions/"; path != want {
		t.Errorf("path = %s, want %s", path, want)
	}
	if contentType != "application/json" {
		t.Errorf("Content-Type = %q, want application/json", contentType)
	}
	gotCookies := map[string]string{}
	for _, ck := range cookies {
		gotCookies[ck.Name] = ck.Value
	}
	if want := map[string]string{"espn_s2": "fake-s2", "SWID": "{FAKE-SWID}"}; !reflect.DeepEqual(gotCookies, want) {
		t.Errorf("cookies = %v, want %v", gotCookies, want)
	}
	want := map[string]any{
		"isLeagueManager": false,
		"teamId":          4.0,
		"type":            "ROSTER",
		"memberId":        "{FAKE-SWID}",
		"scoringPeriodId": 62.0,
		"executionType":   "EXECUTE",
		"items": []any{
			map[string]any{"playerId": 3102530.0, "type": "LINEUP", "fromLineupSlotId": 11.0, "toLineupSlotId": 12.0},
			map[string]any{"playerId": 4277905.0, "type": "LINEUP", "fromLineupSlotId": 12.0, "toLineupSlotId": 11.0},
		},
	}
	if !reflect.DeepEqual(body, want) {
		t.Errorf("body =\n%v\nwant\n%v", body, want)
	}
}

func TestMoveLineupErrors(t *testing.T) {
	tests := []struct {
		name         string
		status       int
		body         string
		want         string // the whole error text, when ESPN gave a reason
		unauthorized bool
	}{
		{
			name:   "ineligible slot",
			status: 409,
			body:   `{"messages":["Jusuf Nurkic is not eligible for the PG slot."],"details":[{"message":"Jusuf Nurkic is not eligible for the PG slot.","shortMessage":"","resolution":null,"type":"TRAN_ROSTER_INELIGIBLE_SLOT","metaData":null}]}`,
			want:   "Jusuf Nurkic is not eligible for the PG slot.",
		},
		{
			name:   "not today",
			status: 409,
			body:   `{"messages":["Transaction type can only be executed in the current scoring period"],"details":[{"message":"Transaction type can only be executed in the current scoring period","type":"TRAN_INVALID_SCORINGPERIOD_NOT_CURRENT"}]}`,
			want:   "Transaction type can only be executed in the current scoring period",
		},
		{name: "expired cookies", status: 401, body: `{"details":[{"message":"not authorized"}]}`, unauthorized: true},
		{name: "forbidden", status: 403, body: `{}`, unauthorized: true},
		{name: "accepted but not executed", status: 200, body: `{"status":"PENDING"}`},
		{name: "server error without a reason", status: 500, body: `oops`},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			c := serverClient(t, func(w http.ResponseWriter, r *http.Request) {
				w.WriteHeader(tt.status)
				w.Write([]byte(tt.body))
			})
			err := c.MoveLineup(context.Background(), 4, 62, []LineupMove{{PlayerID: 1, FromSlot: 11, ToSlot: 0}})
			if err == nil {
				t.Fatal("want an error")
			}
			if errors.Is(err, ErrUnauthorized) != tt.unauthorized {
				t.Errorf("errors.Is(err, ErrUnauthorized) = %v, want %v (err: %v)", !tt.unauthorized, tt.unauthorized, err)
			}
			if tt.want != "" && err.Error() != tt.want {
				t.Errorf("error = %q, want ESPN's reason %q", err, tt.want)
			}
		})
	}
}
