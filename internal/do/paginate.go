package do

import "github.com/digitalocean/godo"

// eachPage walks a godo-paginated collection, calling fn once per page. fn
// returns false to stop early. Every List* helper in this package funnels
// through it so the "read links, bump page" dance lives in exactly one place.
func eachPage(fn func(opt *godo.ListOptions) (*godo.Response, error)) error {
	opt := &godo.ListOptions{PerPage: 200, Page: 1}
	for {
		resp, err := fn(opt)
		if err != nil {
			return err
		}
		if resp == nil || resp.Links == nil || resp.Links.IsLastPage() {
			return nil
		}
		page, err := resp.Links.CurrentPage()
		if err != nil {
			return nil
		}
		opt.Page = page + 1
	}
}
