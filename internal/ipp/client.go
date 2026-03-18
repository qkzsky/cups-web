package ipp

import (
	"bytes"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"strconv"
	"strings"

	"cups-web/internal/logger"
	goipp "github.com/OpenPrinting/goipp"
)

func newIPPRequest(op goipp.Op) *goipp.Message {
	req := goipp.NewRequest(goipp.DefaultVersion, op, 1)
	addOpAttr(req, nil, "attributes-charset", goipp.TagCharset, goipp.String("utf-8"))
	addOpAttr(req, nil, "attributes-natural-language", goipp.TagLanguage, goipp.String("en-US"))
	return req
}

func logIPP(op string, fields map[string]string) {
	logger.Info("ipp "+op, fields)
}

func addOpAttr(req *goipp.Message, attrs map[string]string, name string, tag goipp.Tag, v goipp.Value) {
	req.Operation.Add(goipp.MakeAttribute(name, tag, v))
	if attrs != nil {
		attrs[name] = fmt.Sprintf("%v", v)
	}
}

func doIPPRequest(targetURI string, req *goipp.Message, doc io.Reader) (goipp.Message, error) {
	var rsp goipp.Message
	payload, err := req.EncodeBytes()
	if err != nil {
		return rsp, fmt.Errorf("encode ipp request: %w", err)
	}

	var body io.Reader = bytes.NewBuffer(payload)
	if doc != nil {
		body = io.MultiReader(bytes.NewBuffer(payload), doc)
	}

	httpReq, err := http.NewRequest(http.MethodPost, targetURI, body)
	if err != nil {
		return rsp, fmt.Errorf("create http request: %w", err)
	}
	httpReq.Header.Set("Content-Type", goipp.ContentType)
	httpReq.Header.Set("Accept", goipp.ContentType)

	resp, err := http.DefaultClient.Do(httpReq)
	if resp != nil {
		defer resp.Body.Close()
	}
	if err != nil {
		return rsp, fmt.Errorf("http post: %w", err)
	}
	if resp.StatusCode/100 != 2 {
		return rsp, fmt.Errorf("http status: %s", resp.Status)
	}

	if err := rsp.Decode(resp.Body); err != nil {
		return rsp, fmt.Errorf("decode ipp response: %w", err)
	}
	if goipp.Status(rsp.Code) != goipp.StatusOk {
		return rsp, fmt.Errorf("ipp error: %s", goipp.Status(rsp.Code).String())
	}
	return rsp, nil
}

// SendPrintJob sends data to the printer via IPP using goipp to build the
// IPP Print-Job request. It returns a human-readable status or job identifier
// when available.
// pageSet is optional: "odd", "even", or "" for all pages
func SendPrintJob(printerURI string, r io.Reader, mime string, username string, jobName string, isDuplex bool, isColor bool, pageSet string) (string, error) {
	// Build IPP Print-Job request
	req := newIPPRequest(goipp.OpPrintJob)
	attrs := make(map[string]string)
	addOpAttr(req, attrs, "printer-uri", goipp.TagURI, goipp.String(printerURI))
	if username != "" {
		addOpAttr(req, attrs, "requesting-user-name", goipp.TagName, goipp.String(username))
	}
	if jobName != "" {
		addOpAttr(req, attrs, "job-name", goipp.TagName, goipp.String(jobName))
	}
	if mime == "" {
		mime = "application/octet-stream"
	}
	addOpAttr(req, attrs, "document-format", goipp.TagMimeType, goipp.String(mime))

	// Add duplex printing attribute
	if isDuplex {
		addOpAttr(req, attrs, "sides", goipp.TagKeyword, goipp.String("two-sided-long-edge"))
	} else {
		addOpAttr(req, attrs, "sides", goipp.TagKeyword, goipp.String("one-sided"))
	}

	// Add color mode attribute
	if isColor {
		addOpAttr(req, attrs, "print-color-mode", goipp.TagKeyword, goipp.String("color"))
	} else {
		addOpAttr(req, attrs, "print-color-mode", goipp.TagKeyword, goipp.String("monochrome"))
	}

	// Add page-set attribute for odd/even pages (CUPS standard)
	if pageSet == "odd" || pageSet == "even" {
		addOpAttr(req, attrs, "page-set", goipp.TagKeyword, goipp.String(pageSet))
	}

	// For even pages in manual duplex, also request reverse output order
	// so pages come out in reverse order: 4, 2 instead of 2, 4
	if pageSet == "even" {
		addOpAttr(req, attrs, "outputorder", goipp.TagKeyword, goipp.String("reverse"))
	}

	logIPP("Print-Job", map[string]string{
		"printer": printerURI,
		"user":    username,
		"job":     jobName,
		"attrs":   fmt.Sprintf("%v", attrs),
	})
	rsp, err := doIPPRequest(printerURI, req, r)
	if err != nil {
		return "", err
	}

	// Try to return job-uri or job-id if present in Job attributes
	for _, a := range rsp.Job {
		if a.Name == "job-uri" || a.Name == "job-id" {
			if len(a.Values) > 0 {
				return a.Values[0].V.String(), nil
			}
		}
	}

	return "ok", nil
}

type Printer struct {
	Name           string `json:"name"`
	URI            string `json:"uri"`
	SupportsDuplex bool   `json:"supportsDuplex"`
}

// GetPrinterAttributes fetches printer attributes via IPP Get-Printer-Attributes request
func GetPrinterAttributes(printerURI string) (map[string]interface{}, error) {
	req := newIPPRequest(goipp.OpGetPrinterAttributes)
	attrs := make(map[string]string)
	addOpAttr(req, attrs, "printer-uri", goipp.TagURI, goipp.String(printerURI))
	addOpAttr(req, attrs, "requested-attributes", goipp.TagKeyword, goipp.String("sides-supported"))

	logIPP("Get-Printer-Attributes", map[string]string{
		"printer": printerURI,
		"attrs":   fmt.Sprintf("%v", attrs),
	})
	rsp, err := doIPPRequest(printerURI, req, nil)
	if err != nil {
		return nil, err
	}

	respAttrs := make(map[string]interface{})
	for _, a := range rsp.Printer {
		if a.Name == "sides-supported" {
			var values []string
			for _, v := range a.Values {
				values = append(values, v.V.String())
			}
			respAttrs["sides-supported"] = values
		}
	}
	return respAttrs, nil
}

// CheckDuplexSupport checks if a printer supports automatic duplex printing
func CheckDuplexSupport(printerURI string) bool {
	attrs, err := GetPrinterAttributes(printerURI)
	if err != nil {
		return false
	}

	sidesSupported, ok := attrs["sides-supported"].([]string)
	if !ok {
		return false
	}

	for _, s := range sidesSupported {
		if s == "two-sided-long-edge" || s == "two-sided-short-edge" {
			return true
		}
	}
	return false
}

type JobStatus struct {
	State   string
	Reasons []string
}

// GetJobAttributes fetches job status via IPP Get-Job-Attributes.
// jobID can be a job-uri or a numeric job-id string.
func GetJobAttributes(printerURI string, jobID string) (JobStatus, error) {
	req := newIPPRequest(goipp.OpGetJobAttributes)
	attrs := make(map[string]string)
	target := printerURI
	if strings.HasPrefix(jobID, "ipp://") || strings.HasPrefix(jobID, "http://") || strings.HasPrefix(jobID, "https://") {
		addOpAttr(req, attrs, "job-uri", goipp.TagURI, goipp.String(jobID))
		target = jobID
	} else {
		id, err := strconv.Atoi(jobID)
		if err != nil {
			return JobStatus{}, fmt.Errorf("invalid job id: %s", jobID)
		}
		addOpAttr(req, attrs, "printer-uri", goipp.TagURI, goipp.String(printerURI))
		addOpAttr(req, attrs, "job-id", goipp.TagInteger, goipp.Integer(id))
	}
	addOpAttr(req, attrs, "requested-attributes", goipp.TagKeyword, goipp.String("job-state"))
	addOpAttr(req, attrs, "requested-attributes", goipp.TagKeyword, goipp.String("job-state-reasons"))

	logIPP("Get-Job-Attributes", map[string]string{
		"printer": printerURI,
		"job":     jobID,
		"attrs":   fmt.Sprintf("%v", attrs),
	})
	rsp, err := doIPPRequest(target, req, nil)
	if err != nil {
		return JobStatus{}, err
	}

	status := JobStatus{State: "unknown"}
	for _, a := range rsp.Job {
		switch a.Name {
		case "job-state":
			if len(a.Values) > 0 {
				val := a.Values[0].V.String()
				if n, err := strconv.Atoi(val); err == nil {
					status.State = jobStateName(n)
				} else {
					status.State = val
				}
			}
		case "job-state-reasons":
			for _, v := range a.Values {
				reason := v.V.String()
				if reason != "" {
					status.Reasons = append(status.Reasons, reason)
				}
			}
		}
	}
	return status, nil
}

func jobStateName(code int) string {
	switch code {
	case 3:
		return "pending"
	case 4:
		return "pending-held"
	case 5:
		return "processing"
	case 6:
		return "processing-stopped"
	case 7:
		return "canceled"
	case 8:
		return "aborted"
	case 9:
		return "completed"
	default:
		return "unknown"
	}
}

// CancelJob sends IPP Cancel-Job request.
// jobID can be a job-uri or a numeric job-id string.
func CancelJob(printerURI string, jobID string) error {
	req := newIPPRequest(goipp.OpCancelJob)
	attrs := make(map[string]string)
	target := printerURI
	if strings.HasPrefix(jobID, "ipp://") || strings.HasPrefix(jobID, "http://") || strings.HasPrefix(jobID, "https://") {
		addOpAttr(req, attrs, "job-uri", goipp.TagURI, goipp.String(jobID))
		target = jobID
	} else {
		id, err := strconv.Atoi(jobID)
		if err != nil {
			return fmt.Errorf("invalid job id: %s", jobID)
		}
		addOpAttr(req, attrs, "printer-uri", goipp.TagURI, goipp.String(printerURI))
		addOpAttr(req, attrs, "job-id", goipp.TagInteger, goipp.Integer(id))
	}

	logIPP("Cancel-Job", map[string]string{
		"printer": printerURI,
		"job":     jobID,
		"attrs":   fmt.Sprintf("%v", attrs),
	})
	_, err := doIPPRequest(target, req, nil)
	return err
}

// ListPrinters fetches the CUPS /printers HTML page on the given host (host may
// include a port or scheme) and extracts printers. Returns a slice of Printer
// with an IPP-style URI (ipp://host:631/printers/<name>).
func ListPrinters(host string) ([]Printer, error) {
	// normalize host to a http URL
	u := host
	if !strings.HasPrefix(u, "http://") && !strings.HasPrefix(u, "https://") {
		u = "http://" + u
	}
	parsed, err := url.Parse(u)
	if err != nil {
		return nil, fmt.Errorf("invalid host: %w", err)
	}

	// if no port provided, use 631
	hostOnly := parsed.Host
	if !strings.Contains(hostOnly, ":") {
		hostOnly = hostOnly + ":631"
	}

	listURL := (&url.URL{Scheme: "http", Host: hostOnly, Path: "/printers"}).String()

	resp, err := http.Get(listURL)
	if err != nil {
		return nil, fmt.Errorf("fetch printers page: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode/100 != 2 {
		return nil, fmt.Errorf("http status: %s", resp.Status)
	}

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, fmt.Errorf("read printers page: %w", err)
	}

	// parse anchors like <a href="/printers/Printer_Name">Printer Display</a>
	re := regexp.MustCompile(`(?i)<a[^>]+href=["']/printers/([^"'/>]+)["'][^>]*>([^<]+)</a>`)
	matches := re.FindAllSubmatch(body, -1)
	printers := make([]Printer, 0, len(matches))
	for _, m := range matches {
		name := string(m[1])
		display := string(m[2])
		// build ipp URI
		uri := fmt.Sprintf("http://%s/printers/%s", hostOnly, name)
		// check duplex support
		supportsDuplex := CheckDuplexSupport(uri)
		printers = append(printers, Printer{Name: display, URI: uri, SupportsDuplex: supportsDuplex})
	}

	return printers, nil
}
