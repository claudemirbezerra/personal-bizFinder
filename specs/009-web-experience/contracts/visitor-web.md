# Contract: Visitor web

The product in `personal-bizFinder-front`. Screens stay inside the rules in [data-model.md](../data-model.md). Calls use the baked `VITE_API_BASE_URL` and never a domain Service hostname.

## Routes

| Address | Who | What is on the page |
|---------|-----|---------------------|
| `/` | Anyone | Product name, one short supporting line, search fields (words, category, place), and the results of the latest search. Nothing else |
| `/businesses/{id}` | Anyone | That business, its reviews, and the review form |
| Any other path | Anyone | Not-found state and a way back to `/` |

The first search on `/` runs with the three fields empty and shows the catalog’s first page. Later searches send only the fields the visitor filled. `page` starts at 1 and `size` stays 10. A control for the next page appears only when the array length equals `size`.

## Review form

- Rating is required and is one of 1, 2, 3, 4, 5. The form explains a missing or out-of-range rating and does not POST.
- Comment is optional. A blank comment is omitted. More than 2000 characters is explained on the form and is not POSTed.
- Signed out: the action sends the visitor to sign in. No POST is made.
- Signed in: `POST /api/businesses/{id}/reviews` with `Content-Type: application/json`, body `{ "rating", "comment"? }`, and `Authorization: Bearer <adapter token>` after a token refresh.
- 201: the new review is visible and the business summary is loaded again.
- 409: the sentence “You already reviewed this business.” The existing review stays. No edit and no delete control.
- 401: ask for sign-in again. Do not show the review as saved.
- 429: say to wait and try again. `Retry-After` may be mentioned as a number of seconds when the header is present.
- Other failure: a plain sentence and a way to try again. The response body is not the page.

## Reads

| Action | Call | Auth | Empty / missing |
|--------|------|------|-----------------|
| Search | `GET /api/businesses/search` | None | `200` and `[]` is the empty state |
| Detail | `GET /api/businesses/{id}` | None | 404 is the not-found state |
| Reviews | `GET /api/businesses/{id}/reviews?limit=20&offset=0` | None | `items: []` is the empty review state. A further page uses a higher `offset` |

A slow call shows a loading state in the same page. A network or 5xx failure shows a plain sentence and a retry. The product does not call `GET /api/businesses` and does not call `POST /api/businesses`.

## Session controls

- “Sign in” calls `login()`. “Create account” calls `register()`. Both return to the same product origin.
- The signed-in header has a sign-out action that clears the adapter session.
- Initialization is `check-sso` with PKCE S256 and the login iframe off (research R5). A visitor with no realm session lands signed out without an error page.

## Layout

- Phone width 390 and desktop width 1280 both complete search, open a business, and reach the form without horizontal scrolling of the page.
- One column, one job per route. No stat strip, no promo block, no second task on `/`.
- Loading, empty, not-found, and failure use the same page, not a second layout.

## Smoke tests

Run in the companion project, with the catalog and the adapter mocked:

1. A search response of two businesses renders both names.
2. Choosing to review while signed out does not send a POST.
3. A create that returns 409 renders “You already reviewed this business.”
