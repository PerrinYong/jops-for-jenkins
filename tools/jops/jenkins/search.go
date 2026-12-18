package jenkins

import (
	"context"
	"errors"
	"net/url"
	"strings"
)

type JobMatch struct {
	Job       string `json:"job"`
	Class     string `json:"class,omitempty"`
	Buildable *bool  `json:"buildable,omitempty"`
}

type SearchResult struct {
	Kind          string     `json:"kind"`
	SchemaVersion string     `json:"schemaVersion"`
	Matches       []JobMatch `json:"matches"`
	Scanned       int        `json:"scanned"`
	Folders       int        `json:"folders"`
	Skipped       int        `json:"skipped,omitempty"`
	Truncated     bool       `json:"truncated"`
}

// SearchJobs walks visible children breadth-first, never following server-provided URLs.
func (c *Client) SearchJobs(ctx context.Context, folder, fragment string, depth, limit int) (*SearchResult, error) {
	const maxFolders = 20
	const maxChildren = 500
	if depth < 1 || depth > 5 || limit < 1 || limit > 100 || (strings.TrimSpace(fragment) == "" && folder == "") {
		return nil, errors.New("provide a name fragment or folder, depth 1..5 and limit 1..100")
	}
	type level struct {
		name  string
		depth int
	}
	pending := []level{{folder, 1}}
	result := &SearchResult{Kind: "jenkins.job.search", SchemaVersion: "v1", Matches: []JobMatch{}}
	fragment = strings.ToLower(fragment)
	for i := 0; i < len(pending); i++ {
		if len(result.Matches) == limit {
			result.Truncated = true
			break
		}
		f := pending[i]
		path, prefix := "", ""
		if f.name != "" {
			var err error
			path, err = JobPath(f.name)
			if err != nil {
				return nil, err
			}
			prefix = f.name + "/"
		}
		var data struct {
			Jobs []struct {
				Name      string
				Class     string `json:"_class"`
				Buildable *bool
				Jobs      []struct{}
			}
		}
		result.Folders++
		response, err := c.GetJSONContext(ctx, path+"api/json?tree="+url.QueryEscape("jobs[name,_class,buildable,jobs[name]{0,1}]{0,501}"), &data)
		if err != nil {
			if i > 0 && response != nil && (response.StatusCode == 403 || response.StatusCode == 404) {
				result.Skipped++
				result.Truncated = true
				continue
			}
			return nil, err
		}
		if data.Jobs == nil {
			return nil, errors.New("missing jobs collection, check folder and read access")
		}
		for index, item := range data.Jobs {
			if index >= maxChildren {
				result.Truncated = true
				break
			}
			result.Scanned++
			name := prefix + item.Name
			if _, err := JobPath(name); err != nil || strings.Contains(item.Name, "/") {
				return nil, errors.New("invalid child name in Jenkins response")
			}
			if strings.Contains(strings.ToLower(item.Name), fragment) {
				if len(result.Matches) == limit {
					result.Truncated = true
					return result, nil
				}
				result.Matches = append(result.Matches, JobMatch{name, item.Class, item.Buildable})
			}
			if len(item.Jobs) > 0 {
				if f.depth >= depth || len(pending) >= maxFolders {
					result.Truncated = true
					continue
				}
				pending = append(pending, level{name, f.depth + 1})
			}
		}
	}
	return result, nil
}
