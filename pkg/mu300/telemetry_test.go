package mu300_test

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/atopos31/simdeck/pkg/mu300"
)

type fakeAT struct {
	reply func(cmd string) ([]string, error)
}

func (f *fakeAT) SendAT(_ context.Context, cmd string, _ time.Duration) ([]string, error) {
	return f.reply(cmd)
}

func TestParseSPENGMDAndCOPS(t *testing.T) {
	// LTE serving cell line with negative RSRP (-94.2) and RSRQ (-8.5)
	lte := mu300.ParseSPENGMDLTE(
		"1-100-211--9420--850-0-0-5-0-0-0-123456-12-DL_CA-0-0-0-0-0-0-0-0-0-0-0-0-0-0-4096",
		"0-0-1450-0,5,2-0,0,10,3-120-40",
	)
	if lte == nil {
		t.Fatal("expected LTE cell")
	}
	if lte.Band != 1 || lte.ARFCN != 100 || lte.PCI != 211 || lte.BW != "20M" || lte.CA != "DL_CA" {
		t.Fatalf("unexpected LTE core fields: %+v", lte)
	}
	if lte.RSRP == nil || *lte.RSRP != -94.2 || lte.RSRQ == nil || *lte.RSRQ != -8.5 {
		t.Fatalf("unexpected RSRP/RSRQ: %+v", lte)
	}
	if lte.SINR == nil || *lte.SINR != 14.5 || lte.DLMCS == nil || *lte.DLMCS != 2 || lte.ULMCS == nil || *lte.ULMCS != 1 {
		t.Fatalf("unexpected LTE PHY: %+v", lte)
	}

	// 5G NR serving cell
	nr := mu300.ParseSPENGMDNR("78-627264-512--8850--1050-0-0-100-98765-1-0-0-0-0-0-1850-12-22-50-30")
	if nr == nil || nr.Band != 78 || nr.PCI != 512 || nr.BW != "100M" || nr.SINR == nil || *nr.SINR != 18.5 {
		t.Fatalf("unexpected NR cell: %+v", nr)
	}

	// UCS2 hex operator name ("中国联通")
	op := mu300.ParseCOPS(`+COPS: 0,0,"4E2D56FD8054901A",7`, true)
	if op == nil || op.Name != "中国联通" || !op.Roaming {
		t.Fatalf("unexpected COPS UCS2: %+v", op)
	}
	opNum := mu300.ParseCOPS(`+COPS: 0,2,"46011",7`, true)
	if opNum == nil || opNum.PLMN != "46011" || !strings.Contains(opNum.Name, "China Telecom") {
		t.Fatalf("unexpected COPS numeric: %+v", opNum)
	}
}

func TestATAPDUTransport(t *testing.T) {
	at := &fakeAT{
		reply: func(cmd string) ([]string, error) {
			switch {
			case strings.HasSuffix(cmd, "=?"), strings.HasPrefix(cmd, "AT+CCHC="):
				return nil, nil
			case strings.HasPrefix(cmd, "AT+CCHO="):
				return []string{"+CCHO: 2"}, nil
			case strings.HasPrefix(cmd, "AT+CGLA=2,"):
				return []string{`+CGLA: 4,"9000"`}, nil
			default:
				t.Fatalf("unexpected AT cmd: %s", cmd)
				return nil, nil
			}
		},
	}

	tr := mu300.NewATAPDUTransport(at)
	ctx := context.Background()
	if err := tr.Connect(ctx); err != nil {
		t.Fatalf("Connect: %v", err)
	}
	ch, err := tr.OpenLogicalChannel(ctx, []byte{0xA0, 0x00})
	if err != nil || ch != 2 {
		t.Fatalf("OpenLogicalChannel = %d, %v", ch, err)
	}
	rx, err := tr.Transmit(ctx, []byte{0x82, 0xE2, 0x91, 0x00, 0x03, 0xBF, 0x2D, 0x00})
	if err != nil || len(rx) != 2 || rx[0] != 0x90 || rx[1] != 0x00 {
		t.Fatalf("Transmit = %x, %v", rx, err)
	}
	if err := tr.CloseLogicalChannel(ctx, ch); err != nil {
		t.Fatalf("CloseLogicalChannel: %v", err)
	}
}

func TestScanOperatorsRealF50Output(t *testing.T) {
	at := &fakeAT{
		reply: func(cmd string) ([]string, error) {
			if cmd != "AT+COPS=?" {
				t.Fatalf("unexpected cmd: %s", cmd)
			}
			return []string{
				`+COPS: (2,"CHN-TELECOM","CTCC","46011",7),(1,"CHN-TELECOM","CTCC","46011",11),(1,"CHN-UNICOM","CUCC","46001",7),(1,"CHN-UNICOM","CUCC","46001",11),(1,"CHINA BROADNET","CBN","46015",11),(1,"CHINA MOBILE","CMCC","46000",7),,(0-4),(0-2)`,
			}, nil
		},
	}
	ops, err := mu300.ScanOperators(context.Background(), at)
	if err != nil {
		t.Fatalf("ScanOperators: %v", err)
	}
	if len(ops) != 6 {
		t.Fatalf("len(ops) = %d, want 6: %+v", len(ops), ops)
	}
	if ops[0].PLMN != "46011" || ops[0].Status != 2 || ops[0].ActName != "4G LTE" {
		t.Fatalf("unexpected ops[0]: %+v", ops[0])
	}
	if ops[1].PLMN != "46011" || ops[1].Act != 11 || ops[1].ActName != "5G NR" {
		t.Fatalf("unexpected ops[1]: %+v", ops[1])
	}
}
