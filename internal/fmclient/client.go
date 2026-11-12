//  Copyright (c) 2017-2026 Gigamon, Inc. All rights reserved.
//
//  Author: Gigamon Terraform Team (gigamon-terraform-team@gigamon.com)
//
//  This program is free software: you can redistribute it and/or modify
//  it under the terms of the GNU General Public License as published by
//  the Free Software Foundation, version 3 of the License.
//
//  This program is distributed in the hope that it will be useful,
//  but WITHOUT ANY WARRANTY; without even the implied warranty of
//  MERCHANTABILITY or FITNESS FOR A PARTICULAR PURPOSE. See the
//  GNU General Public License for more details.
//
//  You should have received a copy of the GNU General Public License
//  along with this program. If not, see <https://www.gnu.org/licenses/>

// Client library for Gigamon FM.

package fmclient

import (
	"bytes"
	"context"
	"crypto/tls"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"mime/multipart"
	"net"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/hashicorp/terraform-plugin-log/tflog"
)

// Custom Errors that FM would return
// Codes 1xx - 6xx carry the corresponding HTTP response code, and others imply
// code/communication errors

const (
	ObjectNotFound      int = 404
	RequestConflict     int = 409
	TooManyRequests     int = 429
	CommunicationErrors int = 1000
	GeneralErrors       int = 2000
)

type FMErrors struct {
	Code    int
	Message string
	Err     error
}

func (e *FMErrors) Error() string {
	return fmt.Sprintf(
		"fmclient: error_code: %d, error_message: %s. error: %v",
		e.Code,
		e.Message,
		e.Err,
	)
}

func (e *FMErrors) Unwrap() error {
	return e.Err
}

func (e *FMErrors) ErrorCode() int {
	return e.Code
}

func NewFMError(code int, message string, err error) *FMErrors {
	return &FMErrors{
		Code:    code,
		Message: message,
		Err:     err,
	}
}

type FmClient struct {
	token       string       // Token for authentication and authorization to FM. Currently we only support API based token, we can add other methods later if required
	fmAddress   string       // FM address to reach to
	skipVerify  bool         // Verify the certificate presented by FM
	client      *http.Client // The Client instance for talking to FM
	fmVersion   string       // Version of the FM that we are talking to
	provVersion string       // Our own provider version

	// We are serailizing all non-get FM operations, that is because there seems to be some
	// issues when invoking multiple app adds in the same MS, more than one of them get the
	// same ID
	fmMu sync.Mutex
}

type FmInfo struct {
	Provider        string `json:"provider"`
	ProviderVersion string `json:"providerVersion"`
	FmVersion       string `json:"fmVersion"`
	Compatible      bool   `json:"compatible"`
}

// Create a new instance of FM client, and validate reachability by doing a Version call
func NewFmClient(
	ctx context.Context,
	token, fmAddress string,
	skipVerify bool,
	provVersion string,
) (*FmClient, error) {
	var fmInfo FmInfo

	// For now we will limit parallel request to FM to just one, so limit connections
	httpClient := &http.Client{
		Transport: &http.Transport{
			Dial: (&net.Dialer{
				Timeout:   30 * time.Second,
				KeepAlive: 30 * time.Second,
			}).Dial,
			TLSClientConfig: &tls.Config{
				InsecureSkipVerify: skipVerify,
			},
			MaxIdleConns:    2,
			MaxConnsPerHost: 2,
		},
	}

	fmClient := &FmClient{
		token:       token,
		fmAddress:   fmAddress,
		skipVerify:  skipVerify,
		client:      httpClient,
		provVersion: provVersion,
	}

	// Do a Get Version call to make sure FM is reachable and credentials are ok
	versionUrl := fmt.Sprintf("/api/v1.3/fom/terraform/version/%s/check", provVersion[1:])
	resp, err := fmClient.DoRequest(ctx, "GET", versionUrl, nil, nil, nil, "")
	if err != nil {
		var fmErr *FMErrors
		if errors.As(err, &fmErr) && fmErr.ErrorCode() == ObjectNotFound {
			reqFmVer := strings.Join(strings.Split(provVersion, ".")[0:2], ".")
			return nil, fmt.Errorf("FM version is incompatible. Please upgrade FM to %s.00 or higher", reqFmVer)
		}
		return nil, NewFMError(CommunicationErrors, "Error in getting FM Version", err)
	}

	err = json.Unmarshal(resp, &fmInfo)
	if err != nil {
		return nil, NewFMError(
			GeneralErrors,
			fmt.Sprintf(
				"Error in decoding FM Version.\nResponse body is\n%s\n JSON error is: \n%v",
				resp,
				err,
			),
			err,
		)
	}
	fmClient.fmVersion = fmInfo.FmVersion
	if !fmInfo.Compatible {
		return nil, NewFMError(
			RequestConflict,
			fmt.Sprintf("Gigamon Terraform provider version %s is incompatible with fm version. Please upgrade the provider to %s", provVersion, fmInfo.FmVersion),
			nil,
		)
	}

	fmClient.DumpDetails(ctx)
	return fmClient, nil
}

func (c *FmClient) DumpDetails(ctx context.Context) {
	tflog.Info(ctx, "Dumping FM client details", map[string]any{
		"FMAddress":   c.fmAddress,
		"skipVerify":  c.skipVerify,
		"fmVersion":   c.fmVersion,
		"provVersion": c.provVersion,
	})
}

// Prepare the request content for a file upload. Currently it reads the entire file into
// memory, but later will make it use streaming mode
func (c *FmClient) PrepareFileUpload(
	ctx context.Context,
	fileName string,
	fileFieldName string,
	formFields map[string]string,
) (io.Reader, string, error) {
	var b bytes.Buffer

	w := multipart.NewWriter(&b)

	fhdl, err := os.Open(fileName)
	if err != nil {
		return nil, "", NewFMError(
			GeneralErrors,
			fmt.Sprintf("%s: upload failed", fileName),
			err,
		)
	}
	defer fhdl.Close()

	for key, value := range formFields {
		if err := w.WriteField(key, value); err != nil {
			return nil, "", NewFMError(
				GeneralErrors,
				fmt.Sprintf("%s: failed to write multipart field %q", fileName, key),
				err,
			)
		}
	}

	filePart, err := w.CreateFormFile(fileFieldName, filepath.Base(fileName))
	if err != nil {
		return nil, "", NewFMError(
			GeneralErrors,
			fmt.Sprintf("%s: upload failed", fileName),
			err,
		)
	}
	_, err = io.Copy(filePart, fhdl)
	if err != nil {
		return nil, "", NewFMError(
			GeneralErrors,
			fmt.Sprintf("%s: copy file content failed", fileName),
			err,
		)
	}

	if err := w.Close(); err != nil {
		return nil, "", NewFMError(
			GeneralErrors,
			fmt.Sprintf("%s: finalize multipart upload failed", fileName),
			err,
		)
	}

	return &b, w.FormDataContentType(), nil
}

// Retry the request for some specific errors and get the final response and error
func (c *FmClient) RetryRequest(
	ctx context.Context,
	req *http.Request,
) (*http.Response, error) {
	isWrite := strings.ToLower(req.Method) != "get"
	var resp *http.Response
	var err error
	for range 3 {
		// Bail immediately if the caller's context is already done
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		// Reset the body reader so retries send a complete payload
		if req.GetBody != nil {
			req.Body, err = req.GetBody()
			if err != nil {
				return nil, err
			}
		}
		// Hold the mutex only around the actual HTTP round-trip, not during sleep
		if isWrite {
			c.fmMu.Lock()
		}
		resp, err = c.client.Do(req)
		if isWrite {
			c.fmMu.Unlock()
		}
		if err != nil {
			if errors.Is(err, io.EOF) || os.IsTimeout(err) {
				time.Sleep(2 * time.Second)
				tflog.Info(ctx, "Retrying the request....", map[string]any{})
				continue
			}
			return resp, err
		}
		return resp, err
	}
	return resp, err
}

// Performs an operation on FM
//
//	ctx     -> The user provided ctx, to cancel this operation if user aborts
//	method  -> The method to execute, one of GET, POST, PATCH, DELETE, PUT
//	path    -> The path for the request. does not include the host/port
//	params  -> The request URL parameters to be added to the request
//	headers -> Headers to be added to the request, on top of any standard headers always added
//	body    -> an interface body which is sent as the body. Should be somethign that can be
//	           mapped to a JSON body
//	contentType -> String to be added to the Content-Type header
//
//	The function returns the body of the response (if any, otherwis is null), and an error in
//	case the request could not be completed
func (c *FmClient) DoRequestWithHeaders(
	ctx context.Context,
	method string,
	path string,
	params map[string]string,
	headers map[string]string,
	body io.Reader,
	contentType string,
) ([]byte, http.Header, error) {

	// Form the URL and add query parameters if any
	fmUrl, err := url.Parse(fmt.Sprintf("https://%s/%s", c.fmAddress, strings.TrimPrefix(path, "/")))
	if err != nil {
		return nil, nil, NewFMError(
			GeneralErrors,
			fmt.Sprintf("Unable to form the URL %s %s", c.fmAddress, path),
			err,
		)
	}
	urlParams := fmUrl.Query()
	for p, v := range params {
		urlParams.Add(p, v)
	}
	fmUrl.RawQuery = urlParams.Encode()
	tflog.Info(ctx, "FM Client DoRequest Calling: ", map[string]any{
		"url":          fmUrl.String(),
		"method":       method,
		"params":       params,
		"headers":      headers,
		"content-type": contentType,
	})

	// Buffer the body so RetryRequest can rewind it on each attempt
	var bodyBytes []byte
	if body != nil {
		bodyBytes, err = io.ReadAll(body)
		if err != nil {
			return nil, nil, NewFMError(GeneralErrors, "failed to read request body", err)
		}
	}
	var reqBody io.Reader
	if bodyBytes != nil {
		reqBody = bytes.NewReader(bodyBytes)
	}
	httpReq, err := http.NewRequestWithContext(ctx, method, fmUrl.String(), reqBody)
	if err != nil {
		return nil, nil, NewFMError(
			GeneralErrors,
			fmt.Sprintf("Error in creating request for %s:%s", method, fmUrl.String()),
			err,
		)
	}
	if bodyBytes != nil {
		httpReq.GetBody = func() (io.ReadCloser, error) {
			return io.NopCloser(bytes.NewReader(bodyBytes)), nil
		}
	}

	// Add the default authorization header
	httpReq.Header.Add("Authorization", fmt.Sprintf("Bearer %s", c.token))
	httpReq.Header.Add("Accept", "application/json, text/plain, */*")
	httpReq.Header.Add("Accept-Language", "en-IN,en;q=0.9")
	if bodyBytes != nil {
		httpReq.Header.Add("Content-Type", contentType)
	}

	// Add any additional headers
	for k, v := range headers {
		httpReq.Header.Add(k, v)
	}

	// Perform the operation
	resp, err := c.RetryRequest(ctx, httpReq)
	if err != nil {
		return nil, nil, NewFMError(
			CommunicationErrors,
			fmt.Sprintf("error when making request:  %s:%s", method, fmUrl.String()),
			err,
		)
	}

	defer resp.Body.Close()
	respBody, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, resp.Header, NewFMError(
			GeneralErrors,
			fmt.Sprintf(
				"FM request %s:%s failed when reading the response body.",
				method,
				fmUrl.String(),
			),
			err,
		)
	}
	tflog.Info(ctx, "FM Client DoRequest Response: ", map[string]any{
		"ReturnCode":   resp.StatusCode,
		"ResponseBody": string(respBody),
		"Location":     resp.Header.Get("Location"),
	})
	if resp.StatusCode >= 300 {
		return respBody, resp.Header, NewFMError(
			resp.StatusCode,
			fmt.Sprintf(
				"FM request %s %s failed with error\n %s\nerror content\n %s",
				method,
				fmUrl.String(),
				http.StatusText(resp.StatusCode),
				string(respBody),
			),
			nil,
		)
	}
	return respBody, resp.Header, nil
}

func (c *FmClient) DoRequest(
	ctx context.Context,
	method string,
	path string,
	params map[string]string,
	headers map[string]string,
	body io.Reader,
	contentType string,
) ([]byte, error) {
	respBody, _, err := c.DoRequestWithHeaders(ctx, method, path, params, headers, body, contentType)
	return respBody, err
}
