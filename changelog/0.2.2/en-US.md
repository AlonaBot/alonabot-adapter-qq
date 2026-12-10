# 0.2.2

## Fixed

- Restore headings, lists, blockquotes and separators preserved by SDK rich-text conversion, and adapt list indentation to QQ, fixing literal block markers and shifted nesting.

- Use QQ's current text interaction protocol for mentions and combine adjacent text into one Markdown message, fixing replies that displayed raw `<@OpenID>` text. Text entities and messages with buttons also preserve the correct mention markup.

## Added

- Combine consecutive text and images into one Markdown message using actual image dimensions, preserving mentions, captions, buttons and segment receipt mappings. Image preparation failures return errors before sending. Core media and inline Base64 use QQ material uploads and release quota after confirmed delivery, avoiding expired temporary URLs.

- Log instance startup, successful WebSocket authentication, session resumption, Webhook readiness and callback verification, shutdown, and fatal failures. Failure logs retain the redacted cause and continue reporting failures to Core, so the existing WebUI account page can display the failed state and reason.
