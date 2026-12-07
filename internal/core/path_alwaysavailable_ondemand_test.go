package core

import (
	"bytes"
	"sync/atomic"
	"testing"
	"time"

	"github.com/bluenviron/gortsplib/v5"
	"github.com/bluenviron/gortsplib/v5/pkg/base"
	"github.com/bluenviron/gortsplib/v5/pkg/description"
	"github.com/bluenviron/gortsplib/v5/pkg/format"
	"github.com/pion/rtp"
	"github.com/stretchr/testify/require"

	"github.com/bluenviron/mediamtx/internal/test"
)

var upstreamMarker = []byte{0x65, 0x88, 0x84, 0x21, 0xa0, 0xde, 0xad, 0xbe, 0xef}

func publishUpstream(t *testing.T) (*gortsplib.Client, chan struct{}) {
	media := test.UniqueMediaH264()
	c := &gortsplib.Client{}
	err := c.StartRecording("rtsp://localhost:8555/up", &description.Session{
		Medias: []*description.Media{media, test.UniqueMediaMPEG4Audio()},
	})
	require.NoError(t, err)

	done := make(chan struct{})
	go func() {
		seq := uint16(0)
		ts := uint32(0)
		for {
			select {
			case <-done:
				return
			case <-time.After(40 * time.Millisecond):
			}
			seq++
			ts += 3600
			c.WritePacketRTP(media, &rtp.Packet{ //nolint:errcheck
				Header: rtp.Header{
					Version:        2,
					PayloadType:    96,
					SequenceNumber: seq,
					Timestamp:      ts,
					SSRC:           0x1234,
					Marker:         true,
				},
				Payload: upstreamMarker,
			})
		}
	}()

	return c, done
}

func TestPathAlwaysAvailableOnDemandSourceHoldsReaders(t *testing.T) {
	upstream, ok := newInstance(t, "rtspAddress: :8555\n"+
		"rtspTransports: [tcp]\n"+
		"rtmp: no\nhls: no\nwebrtc: no\nsrt: no\nmoq: no\napi: no\nmetrics: no\n"+
		"paths:\n"+
		"  up:\n")
	require.Equal(t, true, ok)
	defer upstream.Close()

	p, ok := newInstance(t, "rtspTransports: [tcp]\n"+
		"rtmp: no\nhls: no\nwebrtc: no\nsrt: no\nmoq: no\n"+
		"paths:\n"+
		"  test:\n"+
		"    source: rtsp://localhost:8555/up\n"+
		"    rtspTransport: tcp\n"+
		"    sourceOnDemand: yes\n"+
		"    sourceOnDemandCloseAfter: 0s\n"+
		"    alwaysAvailable: yes\n"+
		"    alwaysAvailableTracks:\n"+
		"    - codec: H264\n")
	require.Equal(t, true, ok)
	defer p.Close()

	publisher, stop := publishUpstream(t)

	var fromSource atomic.Int64
	var any atomic.Int64

	tcp := gortsplib.ProtocolTCP
	u, err := base.ParseURL("rtsp://localhost:8554/test")
	require.NoError(t, err)
	reader := gortsplib.Client{Scheme: u.Scheme, Host: u.Host, Protocol: &tcp}
	err = reader.Start()
	require.NoError(t, err)
	defer reader.Close()

	desc, _, err := reader.Describe(u)
	require.NoError(t, err)
	err = reader.SetupAll(desc.BaseURL, desc.Medias)
	require.NoError(t, err)

	var forma *format.H264
	medi := desc.FindFormat(&forma)
	require.NotNil(t, medi)
	reader.OnPacketRTP(medi, forma, func(pkt *rtp.Packet) {
		any.Add(1)
		if bytes.Contains(pkt.Payload, upstreamMarker[1:]) {
			fromSource.Add(1)
		}
	})
	_, err = reader.Play(nil)
	require.NoError(t, err)

	readerEnded := make(chan error, 1)
	go func() { readerEnded <- reader.Wait() }()

	waitFor := func(what string, cond func() bool) {
		t.Helper()
		deadline := time.Now().Add(15 * time.Second)
		for !cond() {
			if time.Now().After(deadline) {
				t.Fatalf("timed out waiting for %s", what)
			}
			select {
			case err := <-readerEnded:
				t.Fatalf("the reader ended: %v", err)
			case <-time.After(50 * time.Millisecond):
			}
		}
	}

	waitFor("the on-demand source", func() bool { return fromSource.Load() > 5 })

	close(stop)
	publisher.Close()
	before := fromSource.Load()
	offline := any.Load()
	waitFor("the offline segment while the source is gone", func() bool { return any.Load() > offline+5 })

	publisher, stop = publishUpstream(t)
	defer publisher.Close()
	defer close(stop)

	waitFor("the restarted source, with the reader held", func() bool { return fromSource.Load() > before+5 })

	select {
	case err := <-readerEnded:
		t.Fatalf("the reader ended: %v", err)
	default:
	}
}
