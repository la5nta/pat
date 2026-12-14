package app

import (
	"net/url"
	"reflect"
	"testing"

	"github.com/la5nta/pat/internal/cmsapi"
)

func Test_toURL(t *testing.T) {
	type args struct {
		channel    cmsapi.GatewayChannel
		targetCall string
	}
	tests := []struct {
		name string
		args args
		want *url.URL
	}{
		{
			name: "ax25 1200",
			args: args{
				channel: cmsapi.GatewayChannel{
					Frequency:      145050000,
					SupportedModes: "Packet 1200",
				},
				targetCall: "K0NTS-10",
			},
			want: parseURL("ax25:///K0NTS-10?freq=145050"),
		},
		{
			name: "ax25 9600",
			args: args{
				channel: cmsapi.GatewayChannel{
					Frequency:      438075000,
					SupportedModes: "Packet 9600",
				},
				targetCall: "HB9AK-14",
			},
			want: parseURL("ax25:///HB9AK-14?freq=438075"),
		},
		{
			name: "adrop 2000",
			args: args{
				channel: cmsapi.GatewayChannel{
					Frequency:      3586500,
					SupportedModes: "ARDOP 2000",
				},
				targetCall: "K0SI",
			},
			want: parseURL("ardop:///K0SI?bw=2000MAX&freq=3585"),
		},
		{
			name: "adrop 500",
			args: args{
				channel: cmsapi.GatewayChannel{
					Frequency:      3584000,
					SupportedModes: "ARDOP 500",
				},
				targetCall: "F1ZWL",
			},
			want: parseURL("ardop:///F1ZWL?bw=500MAX&freq=3582.5"),
		},
		{
			// These are quite rare but are seen in the wild
			name: "adrop 1000",
			args: args{
				channel: cmsapi.GatewayChannel{
					Frequency:      3588000,
					SupportedModes: "ARDOP 1000",
				},
				targetCall: "N3HYM-10",
			},
			want: parseURL("ardop:///N3HYM-10?bw=1000MAX&freq=3586.5"),
		},
		{
			// This is a notional ARDOP station that doesn't specify bandwidth in supportedModes.
			// None appear today in the RMS list, but maybe they could.
			name: "adrop unspec",
			args: args{
				channel: cmsapi.GatewayChannel{
					Frequency:      7584000,
					SupportedModes: "ARDOP",
				},
				targetCall: "T3ST",
			},
			want: parseURL("ardop:///T3ST?freq=7582.5"),
		},
		{
			name: "pactor",
			args: args{
				channel: cmsapi.GatewayChannel{
					Frequency:      1850000,
					SupportedModes: "Pactor 1,2",
				},
				targetCall: "K1EHZ",
			},
			want: parseURL("pactor:///K1EHZ?freq=1848.5"),
		},
		{
			name: "robust packet",
			args: args{
				channel: cmsapi.GatewayChannel{
					Frequency:      7099400,
					SupportedModes: "Robust Packet",
				},
				targetCall: "N3HYM-10",
			},
			want: parseURL("ax25:///N3HYM-10?freq=7099.4"),
		},
		{
			name: "vara hf 500",
			args: args{
				channel: cmsapi.GatewayChannel{
					Frequency:      7064000,
					SupportedModes: "VARA 500",
				},
				targetCall: "W0VG",
			},
			want: parseURL("varahf:///W0VG?bw=500&freq=7062.5"),
		},
		{
			name: "vara hf unspec",
			args: args{
				channel: cmsapi.GatewayChannel{
					Frequency:      7103000,
					SupportedModes: "VARA",
				},
				targetCall: "W0VG",
			},
			want: parseURL("varahf:///W0VG?bw=2300&freq=7101.5"),
		},
		{
			name: "vara hf 2750",
			args: args{
				channel: cmsapi.GatewayChannel{
					Frequency:      3597900,
					SupportedModes: "VARA 2750",
				},
				targetCall: "W1EO",
			},
			want: parseURL("varahf:///W1EO?bw=2750&freq=3596.4"),
		},
		{
			name: "vara fm narrow",
			args: args{
				channel: cmsapi.GatewayChannel{
					Frequency:      145070000,
					SupportedModes: "VARA FM",
				},
				targetCall: "W0TQ",
			},
			// vara transport adapter will default to narrow
			want: parseURL("varafm:///W0TQ?freq=145070"),
		},
		{
			name: "vara fm wide",
			args: args{
				channel: cmsapi.GatewayChannel{
					Frequency:      145510000,
					SupportedModes: "VARA FM WIDE",
				},
				targetCall: "W1AW-10",
			},
			want: parseURL("varafm:///W1AW-10?freq=145510"),
		},
		{
			name: "vardefm announces vara",
			args: args{
				channel: cmsapi.GatewayChannel{
					ServiceCode:    "VARDEFM",
					Frequency:      145030000,
					SupportedModes: "VARA",
				},
				targetCall: "W0NE-10",
			},
			want: parseURL("varafm:///W0NE-10?freq=145030"),
		},
		{
			name: "vardefm announces vara fm wide",
			args: args{
				channel: cmsapi.GatewayChannel{
					ServiceCode:    "VARDEFM",
					Frequency:      145670000,
					SupportedModes: "VARA FM WIDE",
				},
				targetCall: "KU0HN-10",
			},
			want: parseURL("varafm:///KU0HN-10?freq=145670"),
		},
		{
			name: "mercury announces vara",
			args: args{
				channel: cmsapi.GatewayChannel{
					ServiceCode:    "MERCURY",
					Frequency:      7103000,
					SupportedModes: "VARA",
				},
				targetCall: "KO0OOO",
			},
			want: parseURL("mercury:///KO0OOO?bw=2300&freq=7101.5"),
		},
		{
			name: "mercury announces vara 500",
			args: args{
				channel: cmsapi.GatewayChannel{
					ServiceCode:    "MERCURY",
					Frequency:      7103000,
					SupportedModes: "VARA 500",
				},
				targetCall: "KO0OOO",
			},
			want: parseURL("mercury:///KO0OOO?bw=500&freq=7101.5"),
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := toURL(tt.args.channel, tt.args.targetCall); !reflect.DeepEqual(got, tt.want) {
				t.Errorf("toURL() = %v, want %v", got, tt.want)
			}
		})
	}
}

func Test_rewriteExperimentalMode(t *testing.T) {
	tests := []struct {
		name        string
		serviceCode string
		modes       string
		want        string
		wantOK      bool
	}{
		{"data2g vara", "DATA2G", "VARA 2750", "Data2G 2750", true},
		{"data2g ardop filtered", "DATA2G", "ARDOP 2000", "", false},
		{"data2g vara fm filtered", "DATA2G", "VARA FM WIDE", "", false},
		{"mercury vara", "MERCURY", "VARA", "Mercury", true},
		{"mercury ardop filtered", "MERCURY", "ARDOP 2000", "", false},
		{"modem73 packet", "MODEM73", "Packet 2400", "MODEM73 2400", true},
		{"modem73 ardop filtered", "MODEM73", "ARDOP 1000", "", false},
		{"aether vara", "AETHER", "VARA 500", "Aether HF 500", true},
		{"aether ardop filtered", "AETHER", "ARDOP 1000", "", false},
		{"ionhf vara", "IONHF", "VARA", "Ion HF", true},
		{"ionhf vara hf avoids stutter", "IONHF", "VARA HF", "Ion HF", true},
		{"ionhf ardop filtered", "IONHF", "ARDOP", "", false},
		{"vardefm vara", "VARDEFM", "VARA", "VardeFM", true},
		{"vardefm vara fm", "VARDEFM", "VARA FM", "VardeFM", true},
		{"vardefm vara fm wide", "VARDEFM", "VARA FM WIDE", "VardeFM WIDE", true},
		{"vardefm vara 500", "VARDEFM", "VARA 500", "VardeFM 500", true},
		{"vardefm ardop filtered", "VARDEFM", "ARDOP", "", false},
		{"public unchanged", "PUBLIC", "VARA 500", "VARA 500", true},
		{"unknown code unchanged", "MYCLUB", "ARDOP 2000", "ARDOP 2000", true},
		{"case insensitive code and mode", "mercury", "vara 500", "Mercury 500", true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, ok := rewriteExperimentalMode(tt.serviceCode, tt.modes)
			if got != tt.want || ok != tt.wantOK {
				t.Errorf("rewriteExperimentalMode(%q, %q) = (%q, %v), want (%q, %v)",
					tt.serviceCode, tt.modes, got, ok, tt.want, tt.wantOK)
			}
		})
	}
}

func parseURL(str string) *url.URL {
	parse, _ := url.Parse(str)
	return parse
}
