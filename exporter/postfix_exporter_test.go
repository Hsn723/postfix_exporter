package exporter

import (
	"cmp"
	"slices"
	"testing"

	"github.com/prometheus/client_golang/prometheus"
	io_prometheus_client "github.com/prometheus/client_model/go"
	"github.com/stretchr/testify/assert"
)

type testCounterMetric struct {
	Label        []*io_prometheus_client.LabelPair
	CounterValue float64
}

type testHistogramMetric struct {
	Label       []*io_prometheus_client.LabelPair
	SampleCount uint64
	SampleSum   float64
}

func stringPtr(s string) *string {
	return &s
}

type args struct {
	line                       []string
	unsupportedLogEntries      []testCounterMetric
	removedCount               int
	expiredCount               int
	saslFailedCount            int
	outgoingTLS                int
	smtpTLSConnects            []testCounterMetric
	smtpdMessagesProcessed     int
	smtpMessagesProcessed      int
	smtpDeferred               int
	cleanupNotAccepted         int
	smtpConnectionRefused      int
	smtpBounced                int
	smtpDelays                 []testHistogramMetric
	bounceNonDelivery          int
	bounceDelivery             int
	virtualDelivered           int
	postscreenConnects         int
	postscreenConnectsRejected int
	postscreenConnectRejects   []testCounterMetric
	postscreenPasses           int
	postscreenRejects          int
	postscreenTests            int
	postscreenHangups          int
	postscreenAccessList       int
	psdnsblRankSampleCount     uint64
	psdnsblRankSampleSum       float64
}

type testCase struct {
	serviceLabels []ServiceLabel
	name          string
	args          args
}

func testPostfixExporter_CollectFromLogline(t *testing.T, tt testCase) {
	t.Helper()
	e := NewPostfixExporter(nil, nil, true, tt.serviceLabels...)

	for _, line := range tt.args.line {
		e.CollectFromLogLine(line)
	}
	assertCounterEquals(t, e.qmgrRemoves, tt.args.removedCount, "Wrong number of lines counted")
	assertCounterEquals(t, e.qmgrExpires, tt.args.expiredCount, "Wrong number of qmgr expired lines counted")
	assertCounterEquals(t, e.smtpdSASLAuthenticationFailures, tt.args.saslFailedCount, "Wrong number of Sasl counter counted")
	assertCounterEquals(t, e.smtpTLSConnects, tt.args.outgoingTLS, "Wrong number of TLS connections counted")
	assertCounterVecMetricsEquals(t, e.smtpTLSConnects, tt.args.smtpTLSConnects, "Wrong number of TLS connections counted")
	assertCounterEquals(t, e.smtpdProcesses, tt.args.smtpdMessagesProcessed, "Wrong number of smtpd messages processed")
	assertCounterEquals(t, e.smtpProcesses, tt.args.smtpMessagesProcessed, "Wrong number of smtp messages processed")
	assertCounterEquals(t, e.smtpDeferredDSN, tt.args.smtpDeferred, "Wrong number of smtp deferred")
	assertCounterEquals(t, e.smtpDeferreds, tt.args.smtpDeferred, "Wrong number of smtp deferred messages")
	assertCounterEquals(t, e.cleanupNotAccepted, tt.args.cleanupNotAccepted, "Wrong number of messages not accepted by cleanup")
	assertCounterEquals(t, e.smtpBouncedDSN, tt.args.smtpBounced, "Wrong number of smtp bounced")
	assertCounterEquals(t, e.smtpConnectionRefused, tt.args.smtpConnectionRefused, "Wrong number of smtp connection refused")
	assertCounterEquals(t, e.bounceNonDelivery, tt.args.bounceNonDelivery, "Wrong number of non delivery notifications")
	assertCounterEquals(t, e.bounceDelivery, tt.args.bounceDelivery, "Wrong number of delivery status notifications")
	assertCounterEquals(t, e.virtualDelivered, tt.args.virtualDelivered, "Wrong number of delivered mails")
	assertCounterEquals(t, e.postscreenConnects, tt.args.postscreenConnects, "Wrong number of postscreen connects")
	assertCounterEquals(t, e.postscreenConnectsRejected, tt.args.postscreenConnectsRejected, "Wrong number of postscreen connect rejects")
	assertCounterVecMetricsEquals(t, e.postscreenConnectsRejected, tt.args.postscreenConnectRejects, "Wrong postscreen connect reject reasons")
	assertCounterEquals(t, e.postscreenPasses, tt.args.postscreenPasses, "Wrong number of postscreen passes")
	assertCounterEquals(t, e.postscreenRejects, tt.args.postscreenRejects, "Wrong number of postscreen rejects")
	assertCounterEquals(t, e.postscreenTests, tt.args.postscreenTests, "Wrong number of postscreen test failures")
	assertCounterEquals(t, e.postscreenHangups, tt.args.postscreenHangups, "Wrong number of postscreen hangups")
	assertCounterEquals(t, e.postscreenAccessList, tt.args.postscreenAccessList, "Wrong number of postscreen access list events")
	assertHistogramEquals(t, e.postscreenDNSBLRank, tt.args.psdnsblRankSampleCount, tt.args.psdnsblRankSampleSum, "Wrong DNSBL rank histogram")
	assertCounterVecMetricsEquals(t, e.unsupportedLogEntries, tt.args.unsupportedLogEntries, "Wrong number of unsupportedLogEntries")
	assertHistogramVecMetricsEquals(t, e.smtpDelays, tt.args.smtpDelays, "Wrong number of smtp delays")
}

func TestPostfixExporter_CollectFromLogline(t *testing.T) {
	t.Parallel()
	tests := []testCase{
		{
			name: "Single line",
			args: args{
				line: []string{
					"Feb 11 16:49:24 letterman postfix/qmgr[8204]: AAB4D259B1: removed",
				},
				removedCount:    1,
				saslFailedCount: 0,
			},
		},
		{
			name: "Multiple lines",
			args: args{
				line: []string{
					"Feb 11 16:49:24 letterman postfix/qmgr[8204]: AAB4D259B1: removed",
					"Feb 11 16:49:24 letterman postfix/qmgr[8204]: C2032259E6: removed",
					"Feb 11 16:49:24 letterman postfix/qmgr[8204]: B83C4257DC: removed",
					"Feb 11 16:49:24 letterman postfix/qmgr[8204]: 721BE256EA: removed",
					"Feb 11 16:49:25 letterman postfix/qmgr[8204]: CA94A259EB: removed",
					"Feb 11 16:49:25 letterman postfix/qmgr[8204]: AC1E3259E1: removed",
					"Feb 11 16:49:25 letterman postfix/qmgr[8204]: D114D221E3: removed",
					"Feb 11 16:49:25 letterman postfix/qmgr[8204]: A55F82104D: removed",
					"Feb 11 16:49:25 letterman postfix/qmgr[8204]: D6DAA259BC: removed",
					"Feb 11 16:49:25 letterman postfix/qmgr[8204]: E3908259F0: removed",
					"Feb 11 16:49:25 letterman postfix/qmgr[8204]: 0CBB8259BF: removed",
					"Feb 11 16:49:25 letterman postfix/qmgr[8204]: EA3AD259F2: removed",
					"Feb 11 16:49:25 letterman postfix/qmgr[8204]: DDEF824B48: removed",
					"Feb 11 16:49:26 letterman postfix/qmgr[8204]: 289AF21DB9: removed",
					"Feb 11 16:49:26 letterman postfix/qmgr[8204]: 6192B260E8: removed",
					"Feb 11 16:49:26 letterman postfix/qmgr[8204]: F2831259F4: removed",
					"Feb 11 16:49:26 letterman postfix/qmgr[8204]: 09D60259F8: removed",
					"Feb 11 16:49:26 letterman postfix/qmgr[8204]: 13A19259FA: removed",
					"Feb 11 16:49:26 letterman postfix/qmgr[8204]: 2D42722065: removed",
					"Feb 11 16:49:26 letterman postfix/qmgr[8204]: 746E325A0E: removed",
					"Feb 11 16:49:26 letterman postfix/qmgr[8204]: 4D2F125A02: removed",
					"Feb 11 16:49:26 letterman postfix/qmgr[8204]: E30BC259EF: removed",
					"Feb 11 16:49:26 letterman postfix/qmgr[8204]: DC88924DA1: removed",
					"Feb 11 16:49:26 letterman postfix/qmgr[8204]: 2164B259FD: removed",
					"Feb 11 16:49:26 letterman postfix/qmgr[8204]: 8C30525A14: removed",
					"Feb 11 16:49:26 letterman postfix/qmgr[8204]: 8DCCE25A15: removed",
					"Feb 11 16:49:26 letterman postfix/qmgr[8204]: C5217255D5: removed",
					"Feb 11 16:49:27 letterman postfix/qmgr[8204]: D8EE625A28: removed",
					"Feb 11 16:49:27 letterman postfix/qmgr[8204]: 9AD7C25A19: removed",
					"Feb 11 16:49:27 letterman postfix/qmgr[8204]: D0EEE2596C: removed",
					"Feb 11 16:49:27 letterman postfix/qmgr[8204]: DFE732172E: removed",
				},
				removedCount:    31,
				saslFailedCount: 0,
			},
		},
		{
			name: "qmgr expired",
			args: args{
				line: []string{
					"Apr 10 14:50:16 mail postfix/qmgr[3663]: BACE842E72: from=<noreply@domain.com>, status=expired, returned to sender",
					"Apr 10 14:50:16 mail postfix/qmgr[3663]: BACE842E73: from=<noreply@domain.com>, status=force-expired, returned to sender",
				},
				expiredCount: 2,
			},
		},
		{
			name: "SASL Failed",
			args: args{
				line: []string{
					"Apr 26 10:55:19 tcc1 postfix/smtpd[21126]: warning: SASL authentication failure: cannot connect to saslauthd server: Permission denied",
					"Apr 26 10:55:19 tcc1 postfix/smtpd[21126]: warning: SASL authentication failure: Password verification failed",
					"Apr 26 10:55:19 tcc1 postfix/smtpd[21126]: warning: laptop.local[192.168.1.2]: SASL PLAIN authentication failed: generic failure",
				},
				saslFailedCount: 1,
				removedCount:    0,
			},
		},
		{
			name: "SASL login",
			args: args{
				line: []string{
					"Oct 30 13:19:26 mailgw-out1 postfix/smtpd[27530]: EB4B2C19E2: client=xxx[1.2.3.4], sasl_method=PLAIN, sasl_username=user@domain",
					"Feb 24 16:42:00 letterman postfix/smtpd[24906]: 1CF582025C: client=xxx[2.3.4.5]",
				},
				removedCount:           0,
				saslFailedCount:        0,
				outgoingTLS:            0,
				smtpdMessagesProcessed: 2,
			},
		},
		{
			name: "Issue #35",
			args: args{
				line: []string{
					"Jul 24 04:38:17 mail postfix/smtp[30582]: Verified TLS connection established to gmail-smtp-in.l.google.com[108.177.14.26]:25: TLSv1.3 with cipher TLS_AES_256_GCM_SHA384 (256/256 bits) key-exchange X25519 server-signature RSA-PSS (2048 bits) server-digest SHA256",
					"Jul 24 03:28:15 mail postfix/smtp[24052]: Verified TLS connection established to mx2.comcast.net[2001:558:fe21:2a::6]:25: TLSv1.2 with cipher ECDHE-RSA-AES256-GCM-SHA384 (256/256 bits)",
				},
				removedCount:           0,
				saslFailedCount:        0,
				outgoingTLS:            2,
				smtpdMessagesProcessed: 0,
				smtpTLSConnects: []testCounterMetric{
					{
						Label: []*io_prometheus_client.LabelPair{
							{
								Name:  new("trust"),
								Value: new("Verified"),
							},
							{
								Name:  new("protocol"),
								Value: new("TLSv1.3"),
							},
							{
								Name:  new("cipher"),
								Value: new("TLS_AES_256_GCM_SHA384"),
							},
							{
								Name:  new("secret_bits"),
								Value: new("256"),
							},
							{
								Name:  new("algorithm_bits"),
								Value: new("256"),
							},
							{
								Name:  new("key_exchange"),
								Value: new("X25519"),
							},
						},
						CounterValue: 1,
					},
					{
						Label: []*io_prometheus_client.LabelPair{
							{
								Name:  new("trust"),
								Value: new("Verified"),
							},
							{
								Name:  new("protocol"),
								Value: new("TLSv1.2"),
							},
							{
								Name:  new("cipher"),
								Value: new("ECDHE-RSA-AES256-GCM-SHA384"),
							},
							{
								Name:  new("secret_bits"),
								Value: new("256"),
							},
							{
								Name:  new("algorithm_bits"),
								Value: new("256"),
							},
							{
								Name:  new("key_exchange"),
								Value: new(""),
							},
						},
						CounterValue: 1,
					},
				},
			},
		},
		{
			name: "Testing delays",
			args: args{
				line: []string{
					"Feb 24 16:18:40 letterman postfix/smtp[59649]: 5270320179: to=<hebj@telia.com>, relay=mail.telia.com[81.236.60.210]:25, delay=2017, delays=0.1/2017/0.03/0.05, dsn=2.0.0, status=sent (250 2.0.0 6FVIjIMwUJwU66FVIjAEB0 mail accepted for delivery)",
				},
				removedCount:           0,
				saslFailedCount:        0,
				outgoingTLS:            0,
				smtpdMessagesProcessed: 0,
				smtpMessagesProcessed:  1,
				smtpDelays: []testHistogramMetric{
					{
						Label: []*io_prometheus_client.LabelPair{
							{
								Name:  new("stage"),
								Value: new("before_queue_manager"),
							},
						},
						SampleCount: 1,
						SampleSum:   0.1,
					},
					{
						Label: []*io_prometheus_client.LabelPair{
							{
								Name:  new("stage"),
								Value: new("queue_manager"),
							},
						},
						SampleCount: 1,
						SampleSum:   2017,
					},
					{
						Label: []*io_prometheus_client.LabelPair{
							{
								Name:  new("stage"),
								Value: new("connection_setup"),
							},
						},
						SampleCount: 1,
						SampleSum:   0.03,
					},
					{
						Label: []*io_prometheus_client.LabelPair{
							{
								Name:  new("stage"),
								Value: new("transmission"),
							},
						},
						SampleCount: 1,
						SampleSum:   0.05,
					},
				},
			},
		},
		{
			name: "Testing different smtp statuses",
			args: args{
				line: []string{
					"Dec 29 02:54:09 mail postfix/smtp[7648]: 732BB407C3: host mail.domain.com[1.1.1.1] said: 451 DT:SPM 163 mx13,P8CowECpNVM_oEVaenoEAQ--.23796S3 1514512449, please try again 15min later (in reply to end of DATA command)",
					"Dec 29 02:54:12 mail postfix/smtp[7648]: 732BB407C3: to=<redacted@domain.com>, relay=mail.domain.com[1.1.1.1]:25, delay=6.2, delays=0.1/0/5.2/0.87, dsn=4.0.0, status=deferred (host mail.domain.com[1.1.1.1] said: 451 DT:SPM 163 mx40,WsCowAAnEhlCoEVa5GjcAA--.20089S3 1514512452, please try again 15min later (in reply to end of DATA command))",
					"Dec 29 03:03:48 mail postfix/smtp[8492]: 732BB407C3: to=<redacted@domain.com>, relay=mail.domain.com[1.1.1.1]:25, delay=582, delays=563/16/1.7/0.81, dsn=5.0.0, status=bounced (host mail.domain.com[1.1.1.1] said: 554 DT:SPM 163 mx9,O8CowEDJVFKCokVaRhz+AA--.26016S3 1514513028,please see http://mail.domain.com/help/help_spam.htm?ip= (in reply to end of DATA command))",
					"Dec 29 03:03:48 mail postfix/bounce[9321]: 732BB407C3: sender non-delivery notification: 5DE184083C",
				},
				smtpMessagesProcessed: 2,
				smtpDeferred:          1,
				smtpBounced:           1,
				bounceNonDelivery:     1,
			},
		},
		{
			name: "Testing cleanup not accepting a message",
			args: args{
				line: []string{
					"Dec 29 02:54:09 mail postfix/cleanup[7648]: warning: 732BB407C3: header_checks map lookup problem -- message not accepted, try again later",
				},
				cleanupNotAccepted: 1,
			},
		},
		{
			name: "Testing cleanup logging a header with the not accepted text",
			args: args{
				line: []string{
					"Dec 27 15:18:15 mail postfix/cleanup[202]: D6EBC1846E61: warning: header Subject: message not accepted, try again later from local; from=<root@mail.test> to=<b@example.com>",
				},
				unsupportedLogEntries: []testCounterMetric{
					{
						Label: []*io_prometheus_client.LabelPair{
							{
								Name:  stringPtr("level"),
								Value: stringPtr(""),
							},
							{
								Name:  stringPtr("service"),
								Value: stringPtr("cleanup"),
							},
						},
						CounterValue: 1,
					},
				},
			},
		},
		{
			name: "Testing virtual delivered",
			args: args{
				line: []string{
					"Apr  7 15:35:20 123-mail postfix/virtual[20235]: 199041033BE: to=<me@domain.fr>, relay=virtual, delay=0.08, delays=0.08/0/0/0, dsn=2.0.0, status=sent (delivered to maildir)",
				},
				virtualDelivered: 1,
			},
		},
		{
			name: "Testing postscreen stats",
			args: args{
				line: []string{
					"Feb 24 16:18:40 letterman postfix/postscreen[1234]: CONNECT from [1.2.3.4]:5678 to [5.6.7.8]:25",
					"Feb 24 16:18:40 letterman postfix/postscreen[1234]: NOQUEUE: reject: CONNECT from [1.2.3.4]:5678: too many connections",
					"Feb 24 16:18:40 letterman postfix/postscreen[1234]: NOQUEUE: reject: CONNECT from [1.2.3.4]:5678: all screening ports busy",
					"Feb 24 16:18:40 letterman postfix/postscreen[1234]: NOQUEUE: reject: CONNECT from [1.2.3.4]:5678: all server ports busy",
					"Feb 24 16:18:40 letterman postfix/postscreen[1234]: PASS NEW [1.2.3.4]:5678",
					"Feb 24 16:18:40 letterman postfix/postscreen[1234]: PASS OLD [9.8.7.6]:1234",
					"Feb 24 16:18:40 letterman postfix/postscreen[1234]: DNSBL rank 3 for [1.2.3.4]:5678",
					"Feb 24 16:18:40 letterman postfix/postscreen[1234]: PREGREET 14 after 0.18 from [1.2.3.4]:5678: EHLO [74.207.242.122]",
					"Feb 24 16:18:40 letterman postfix/postscreen[1234]: HANGUP after 2.5 from [1.2.3.4]:5678 in tests after SMTP handshake",
					"Feb 24 16:18:40 letterman postfix/postscreen[1234]: NOQUEUE: reject: RCPT from [1.2.3.4]:5678: 550 5.7.1 Service unavailable; client [1.2.3.4] blocked using zen.spamhaus.org; from=<a@b.com> to=<c@d.com> proto=ESMTP helo=<x>",
				},
				postscreenConnects:         1,
				postscreenConnectsRejected: 3,
				postscreenConnectRejects: []testCounterMetric{
					{Label: []*io_prometheus_client.LabelPair{{Name: stringPtr("reason"), Value: stringPtr("too many connections")}}, CounterValue: 1},
					{Label: []*io_prometheus_client.LabelPair{{Name: stringPtr("reason"), Value: stringPtr("all screening ports busy")}}, CounterValue: 1},
					{Label: []*io_prometheus_client.LabelPair{{Name: stringPtr("reason"), Value: stringPtr("all server ports busy")}}, CounterValue: 1},
				},
				postscreenPasses:       2,
				postscreenRejects:      1,
				postscreenTests:        1,
				postscreenHangups:      1,
				psdnsblRankSampleCount: 1,
				psdnsblRankSampleSum:   3,
			},
		},
		{
			name: "Testing postscreen allow/deny list",
			args: args{
				line: []string{
					"Feb 24 16:18:40 letterman postfix/postscreen[3508454]: ALLOWLISTED [69.171.232.146]:61236",
					"Feb 24 16:18:40 letterman postfix/postscreen[3508454]: WHITELISTED [69.171.232.147]:61236",
					"Feb 24 16:18:40 letterman postfix/postscreen[3508454]: DENYLISTED [1.2.3.4]:5678",
					"Feb 24 16:18:40 letterman postfix/postscreen[3508454]: BLACKLISTED [1.2.3.5]:5678",
				},
				postscreenAccessList: 4,
			},
		},
		{
			name: "Testing levels of unsupported entries",
			args: args{
				line: []string{
					"Feb 14 19:05:25 123-mail postfix/smtpd[1517]: table hash:/etc/postfix/virtual_mailbox_maps(0,lock|fold_fix) has changed -- restarting",
					"Mar 16 12:28:02 123-mail postfix/smtpd[16268]: fatal: file /etc/postfix/main.cf: parameter default_privs: unknown user name value: nobody",
					"Mar 16 23:30:44 123-mail postfix/qmgr[29980]: warning: please avoid flushing the whole queue when you have",
					"Mar 16 23:30:44 123-mail postfix/qmgr[29980]: warning: lots of deferred mail, that is bad for performance",
				},
				unsupportedLogEntries: []testCounterMetric{
					{
						Label: []*io_prometheus_client.LabelPair{
							{
								Name:  stringPtr("level"),
								Value: stringPtr(""),
							},
							{
								Name:  stringPtr("service"),
								Value: stringPtr("smtpd"),
							},
						},
						CounterValue: 1,
					},
					{
						Label: []*io_prometheus_client.LabelPair{
							{
								Name:  stringPtr("level"),
								Value: stringPtr("fatal"),
							},
							{
								Name:  stringPtr("service"),
								Value: stringPtr("smtpd"),
							},
						},
						CounterValue: 1,
					},
					{
						Label: []*io_prometheus_client.LabelPair{
							{
								Name:  stringPtr("level"),
								Value: stringPtr("warning"),
							},
							{
								Name:  stringPtr("service"),
								Value: stringPtr("qmgr"),
							},
						},
						CounterValue: 2,
					},
				},
			},
		},
		{
			name: "User-defined service labels",
			args: args{
				line: []string{
					"Feb 11 16:49:24 letterman postfix/relay/smtp[8204]: AAB4D259B1: to=<me@example.net>, relay=example.com[127.0.0.1]:25, delay=0.1, delays=0.1/0/0/0, dsn=2.0.0, status=sent (250 2.0.0 Ok: queued as AAB4D259B1)",
					"Feb 11 16:49:24 letterman postfix/smtp[8204]: AAB4D259B1: to=<ignoreme@example.net>, relay=example.com[127.0.0.1]:25, delay=0.1, delays=0.1/0/0/0, dsn=2.0.0, status=sent (250 2.0.0 Ok: queued as AAB4D259B1)",
				},
				smtpMessagesProcessed: 1,
				unsupportedLogEntries: []testCounterMetric{
					{
						Label: []*io_prometheus_client.LabelPair{
							{
								Name:  stringPtr("level"),
								Value: stringPtr(""),
							},
							{
								Name:  stringPtr("service"),
								Value: stringPtr("smtp"),
							},
						},
						CounterValue: 1,
					},
				},
			},
			serviceLabels: []ServiceLabel{
				WithSmtpLabels([]string{"relay/smtp"}),
			},
		},
		{
			name: "Testing smtp connection refused",
			args: args{
				line: []string{
					"Feb 11 16:49:24 letterman postfix/smtp[8204]: connect to example.com[127.0.0.1]:25: Connection refused",
				},
				smtpConnectionRefused: 1,
			},
		},
		{
			name: "Testing bounce delivery status notification",
			args: args{
				line: []string{
					"Feb 11 16:49:24 letterman postfix/bounce[8204]: AAB4D259B1: sender delivery status notification: 5DE184083C",
				},
				bounceDelivery: 1,
			},
		},
	}
	for _, tt := range tests {
		tt := tt
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			testPostfixExporter_CollectFromLogline(t, tt)
		})
	}
}
func assertCounterEquals(t *testing.T, counter prometheus.Collector, expected int, message string) {
	if counter == nil || expected <= 0 {
		return
	}
	switch counter := counter.(type) {
	case *prometheus.CounterVec:
		metricsChan := make(chan prometheus.Metric)
		go func() {
			counter.Collect(metricsChan)
			close(metricsChan)
		}()
		var count = 0
		for metric := range metricsChan {
			metricDto := io_prometheus_client.Metric{}
			_ = metric.Write(&metricDto)
			count += int(*metricDto.Counter.Value)
		}
		assert.Equal(t, expected, count, message)
	case prometheus.Counter:
		metricsChan := make(chan prometheus.Metric)
		go func() {
			counter.Collect(metricsChan)
			close(metricsChan)
		}()
		var count = 0
		for metric := range metricsChan {
			metricDto := io_prometheus_client.Metric{}
			_ = metric.Write(&metricDto)
			count += int(*metricDto.Counter.Value)
		}
		assert.Equal(t, expected, count, message)
	default:
		t.Fatal("Type not implemented")
	}
}
func assertCounterVecMetricsEquals(t *testing.T, counter *prometheus.CounterVec, expected []testCounterMetric, message string) {
	if expected == nil {
		return
	}
	metricsChan := make(chan prometheus.Metric)
	go func() {
		counter.Collect(metricsChan)
		close(metricsChan)
	}()
	sortLabels := func(labels []*io_prometheus_client.LabelPair) []*io_prometheus_client.LabelPair {
		sorted := slices.Clone(labels)
		slices.SortFunc(sorted, func(a, b *io_prometheus_client.LabelPair) int {
			return cmp.Compare(a.GetName(), b.GetName())
		})
		return sorted
	}
	normalizedExpected := make([]testCounterMetric, len(expected))
	for i, e := range expected {
		normalizedExpected[i] = testCounterMetric{
			Label:        sortLabels(e.Label),
			CounterValue: e.CounterValue,
		}
	}
	expected = normalizedExpected
	var res []testCounterMetric
	for metric := range metricsChan {
		metricDto := io_prometheus_client.Metric{}
		_ = metric.Write(&metricDto)
		cm := testCounterMetric{
			Label:        sortLabels(metricDto.Label),
			CounterValue: *metricDto.Counter.Value,
		}
		res = append(res, cm)
	}
	assert.ElementsMatch(t, expected, res, message)
}

func assertHistogramEquals(t *testing.T, hist prometheus.Histogram, expectedCount uint64, expectedSum float64, message string) {
	t.Helper()

	metric := &io_prometheus_client.Metric{}
	err := hist.Write(metric)
	assert.NoError(t, err)

	if assert.NotNil(t, metric.Histogram) {
		assert.Equal(t, expectedCount, metric.Histogram.GetSampleCount(), message)
		assert.InDelta(t, expectedSum, metric.Histogram.GetSampleSum(), 0.0001, message)
	}
}

func assertHistogramVecMetricsEquals(t *testing.T, hist *prometheus.HistogramVec, expected []testHistogramMetric, message string) {
	if expected == nil {
		return
	}
	metricsChan := make(chan prometheus.Metric)
	go func() {
		hist.Collect(metricsChan)
		close(metricsChan)
	}()
	var res []testHistogramMetric
	for metric := range metricsChan {
		metricDto := io_prometheus_client.Metric{}
		_ = metric.Write(&metricDto)
		hm := testHistogramMetric{
			Label:       metricDto.Label,
			SampleCount: metricDto.Histogram.GetSampleCount(),
			SampleSum:   metricDto.Histogram.GetSampleSum(),
		}
		res = append(res, hm)
	}
	assert.ElementsMatch(t, expected, res, message)
}
