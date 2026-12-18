# NoCall Go SDK

Official Go client for the [NoCall API](https://nocall.io): phone number lookup, who is calling, spam call and SMS scam checks, for phone numbers from every country.

> **Status: coming soon.** This SDK is not released yet. Until it is, you can call the REST API directly.

## Use the API today

Create an API key in your NoCall account, then look up a number:

```bash
curl --request POST 'https://api.nocall.io/v2/who-calls' \
  --header "Authorization: Bearer $NOCALL_API_KEY" \
  --header 'Content-Type: application/json' \
  --header "Idempotency-Key: $(uuidgen)" \
  --data '{"phone":"+12025550123","country":"US"}'
```

Keep your API key on your server and never commit it to a repository.

## Documentation

- Guides and API reference: [NoCall-App/nocall-docs](https://github.com/NoCall-App/nocall-docs)
- OpenAPI spec: [api.nocall.io/v1/data/openapi.json](https://api.nocall.io/v1/data/openapi.json)
- Support: [support@nocall.io](mailto:support@nocall.io)

© Byteguard Sociedad Limitada
