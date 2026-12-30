# web

The chi router: `/healthz`, `/readyz`, sign-in and sign-out, the JSON API under `/api/v1` and the HTML pages. Pages are templ components in `pages.templ`; run `make gen` after changing one and commit the generated file. Every response carries a content security policy, and cross-site form posts are refused.
