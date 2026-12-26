# The key formats

`rules/formats.json` holds the shapes of 117 kinds of keys. `claimtag scan`, the hooks of the AI tools and the browser extension all read this one file. A text with such a shape is reported as `format/ID`, wherever it stands: see [DETECTION.md](DETECTION.md).

A pattern alone decides nothing about a key: it does not say whether the key works. claimtag never asks the provider, because that would send the key out.

**Sources.** Where a source is named, it was read on 27 December 2026. "Beginning only" means that the provider says how its keys begin and not how long they are: the pattern then asks for more characters than a placeholder such as `tvly-YOUR_API_KEY` has. "Seen in use" means that no page of the provider was found that describes the key. An empty field means that no source was written down when the format was added.

**A key of yours is not in the list?** It is still found under a name that says secret, or alone, by the other rules. To add its shape:

1. Find where the provider describes it. A shape that nobody documents changes without notice.
2. Add it to `rules/formats.json`. The pattern has to work in Go and in JavaScript, and it needs a fixed text of three characters or more, at the beginning or at a fixed distance from it. That text is what makes the search fast.
3. Add a made-up key to `rules/examples.json`. It has the word FAKE in it, and one letter of its beginning is written as `\u….`, so that no scanner takes the file for a leak.
4. Add a row here, and run `go test ./rules`.

| ID | What it is | The fixed text in it | Source |
| --- | --- | --- | --- |
| `stripe-secret` | Stripe secret key | `rk_live_`, `rk_test_`, `sk_live_`, `sk_test_` |  |
| `stripe-webhook` | Stripe webhook secret | `whsec_` |  |
| `github-token` | GitHub token | `gho_`, `ghp_`, `ghr_`, `ghs_`, `ghu_` | [GitHub](https://github.blog/changelog/2026-10-02-stateless-github-app-installation-tokens-rolled-out/) |
| `github-pat` | GitHub fine-grained token | `github_pat_` |  |
| `gitlab-pat` | GitLab token | `glpat-` | [GitLab](https://docs.gitlab.com/security/tokens/) |
| `aws-access-key-id` | AWS access key id | `ABIA`, `ACCA`, `AKIA`, `ASIA` |  |
| `google-api-key` | Google API key | `AIza` |  |
| `slack-token` | Slack token | `xoxa-`, `xoxb-`, `xoxc-`, `xoxd-`, `xoxe-`, … |  |
| `anthropic-key` | Anthropic API key | `sk-ant-` |  |
| `openrouter-key` | OpenRouter API key | `sk-or-v1-` | [OpenRouter](https://openrouter.ai/docs/api_reference/authentication) |
| `langfuse-key` | Langfuse secret key | `sk-lf-` | [Langfuse](https://langfuse.com/docs/observability/get-started), beginning only |
| `openai-key` | API key of OpenAI or a similar service | `sk-` | DeepSeek and many others use the same beginning |
| `npm-token` | npm token | `npm_` |  |
| `sendgrid-key` | SendGrid API key | `SG.` |  |
| `huggingface-token` | Hugging Face token | `hf_` |  |
| `jwt` | JSON Web Token | `eyJ` |  |
| `private-key` | private key block | `-----BEGIN ` |  |
| `xai-key` | xAI API key | `xai-` |  |
| `google-auth-key` | Google AI Studio key | `AQ.` | [Google](https://ai.google.dev/gemini-api/docs/api-key), which calls them auth keys; how they begin is from its forum |
| `google-oauth-secret` | Google OAuth client secret | `GOCSPX-` |  |
| `google-oauth-token` | Google OAuth access token | `ya29.` |  |
| `groq-key` | Groq API key | `gsk_` |  |
| `replicate-token` | Replicate token | `r8_` |  |
| `perplexity-key` | Perplexity API key | `pplx-` |  |
| `pinecone-key` | Pinecone API key | `pcsk_` |  |
| `langsmith-key` | LangSmith API key | `lsv2_pt_`, `lsv2_sk_` |  |
| `pypi-token` | PyPI token | `pypi-AgEIcHlwaS5vcmc` |  |
| `rubygems-key` | RubyGems API key | `rubygems_` |  |
| `docker-token` | Docker Hub token | `dckr_pat_` |  |
| `gitlab-other` | GitLab runner or deploy token | `glagent-`, `glcbt-`, `gldt-`, `glffct-`, `glft-`, … | [GitLab](https://docs.gitlab.com/security/tokens/) |
| `bitbucket-password` | Bitbucket app password | `ATBB` |  |
| `atlassian-token` | Atlassian API token | `ATATT3`, `ATCTT3` |  |
| `circleci-token` | CircleCI token | `CCIPAT_` |  |
| `buildkite-token` | Buildkite token | `bkua_` |  |
| `sonar-token` | SonarQube token | `sqa_`, `sqp_`, `squ_` |  |
| `jfrog-key` | JFrog API key | `AKCp` |  |
| `slack-app-token` | Slack app token | `xapp-` |  |
| `slack-webhook` | Slack webhook address | `https://hooks.slack.com/services/`, `https://hooks.slack.com/triggers/`, `https://hooks.slack.com/workflows/` |  |
| `discord-webhook` | Discord webhook address | `https://discord` |  |
| `telegram-bot-token` | Telegram bot token | `:AA` inside |  |
| `shopify-token` | Shopify token | `shpat_`, `shpca_`, `shppa_`, `shpss_` |  |
| `square-token` | Square token | `sq0atp-`, `sq0csp-` |  |
| `digitalocean-token` | DigitalOcean token | `doo_v1_`, `dop_v1_`, `dor_v1_`, `dos_v1_` |  |
| `heroku-key` | Heroku API key | `HRKU-` |  |
| `netlify-token` | Netlify token | `nfp_` |  |
| `render-key` | Render API key | `rnd_` |  |
| `neon-key` | Neon API key | `napi_` |  |
| `supabase-key` | Supabase secret key | `sb_secret_`, `sbp_` |  |
| `planetscale-token` | PlanetScale token | `pscale_oauth_`, `pscale_pw_`, `pscale_tkn_` |  |
| `airtable-token` | Airtable token | `pat` |  |
| `contentful-token` | Contentful token | `CFPAT-` |  |
| `notion-token` | Notion token | `ntn_`, `secret_` |  |
| `linear-key` | Linear API key | `lin_api_` |  |
| `figma-token` | Figma token | `figd_` |  |
| `postman-key` | Postman API key | `PMAK-` |  |
| `newrelic-key` | New Relic API key | `NRAK-` |  |
| `grafana-token` | Grafana token | `glc_`, `glsa_` |  |
| `sentry-token` | Sentry token | `sntrys_`, `sntryu_` |  |
| `doppler-token` | Doppler token | `dp.audit.`, `dp.ct.`, `dp.pt.`, `dp.sa.`, `dp.scim.`, `dp.st.` |  |
| `vault-token` | HashiCorp Vault token | `hvb.`, `hvs.` |  |
| `terraform-token` | Terraform Cloud token | `.atlasv1.` behind 14 other characters |  |
| `pulumi-token` | Pulumi token | `pul-` |  |
| `tailscale-key` | Tailscale key | `tskey-api-`, `tskey-auth-`, `tskey-client-` |  |
| `onepassword-token` | 1Password service account token | `ops_eyJ` |  |
| `age-secret-key` | age secret key | `AGE-SECRET-KEY-1` |  |
| `azure-storage-key` | Azure storage account key | `AccountKey=` |  |
| `mapbox-token` | Mapbox secret token | `sk.eyJ` |  |
| `dropbox-token` | Dropbox access token | `sl.` |  |
| `meta-token` | Meta access token | `EAA` |  |
| `aws-bedrock-key` | Amazon Bedrock API key | `ABSK`, `bedrock-api-key-` | Seen in use |
| `azure-key` | Azure key | `JQQJ99`, `JQQJ9D`, `JQQJ9H` behind 52 other characters | [Microsoft](https://github.com/microsoft/security-utilities/tree/main/GeneratedRegexPatterns) |
| `azure-ad-secret` | Microsoft Entra client secret | `7Q~`, `8Q~` behind 3 other characters | [Microsoft](https://github.com/microsoft/security-utilities/tree/main/GeneratedRegexPatterns) |
| `azure-function-key` | Azure Functions key | `AzFu` behind 44 other characters | [Microsoft](https://github.com/microsoft/security-utilities/tree/main/GeneratedRegexPatterns) |
| `azure-search-key` | Azure AI Search key | `AzSeA`, `AzSeB`, `AzSeC`, `AzSeD` behind 42 other characters | [Microsoft](https://github.com/microsoft/security-utilities/tree/main/GeneratedRegexPatterns) |
| `azure-service-key` | Azure service key | `+AEh`, `+ARm`, `+ASb`, `AIoT`, `AZEG`, `AzCa` behind 33 other characters | [Microsoft](https://github.com/microsoft/security-utilities/tree/main/GeneratedRegexPatterns) |
| `azure-account-key` | Azure account key | `+ABa`, `+AMC`, `+ASt`, `ACDb`, `APIM` behind 76 other characters | [Microsoft](https://github.com/microsoft/security-utilities/tree/main/GeneratedRegexPatterns) |
| `azure-registry-key` | Azure container registry password | `+ACRA`, `+ACRB`, `+ACRC`, `+ACRD` behind 42 other characters | [Microsoft](https://github.com/microsoft/security-utilities/tree/main/GeneratedRegexPatterns) |
| `azure-sas` | Azure shared access signature | `sig=` inside | [Microsoft](https://github.com/microsoft/security-utilities/tree/main/GeneratedRegexPatterns) |
| `cloudflare-token` | Cloudflare API token | `cfast_`, `cfat_`, `cfk_`, `cfut_` | [Cloudflare](https://blog.cloudflare.com/improved-developer-security/) |
| `vercel-token` | Vercel token | `vca_`, `vci_`, `vck_`, `vcp_`, `vcr_` | [Vercel](https://vercel.com/changelog/new-token-formats-and-secret-scanning), beginning only |
| `fly-token` | Fly.io token | `fm1`, `fm2`, `fo1` | [Fly.io](https://fly.io/docs/security/tokens/), beginning only |
| `convex-deploy-key` | Convex deploy key | `dev:`, `preview:`, `prod:`, `project:` | [Convex](https://docs.convex.dev/cli/deploy-key-types) |
| `mongodb-atlas-secret` | MongoDB Atlas client secret | `mdb_sa_sk_` | [MongoDB](https://www.mongodb.com/docs/atlas/configure-api-access/), beginning only |
| `databricks-token` | Databricks token | `dapi` | [Microsoft](https://github.com/microsoft/security-utilities/tree/main/GeneratedRegexPatterns) |
| `openshift-token` | OpenShift token | `sha256~` | [Red Hat](https://docs.redhat.com/en/documentation/openshift_container_platform/4.15/html/oauth_apis/oauthaccesstoken-oauth-openshift-io-v1) |
| `yandex-api-key` | Yandex Cloud API key | `AQVN` | [Yandex Cloud](https://yandex.cloud/en/docs/security/operations/search-secrets) |
| `yandex-iam-token` | Yandex Cloud IAM token | `t1.` | [Yandex Cloud](https://yandex.cloud/en/docs/security/operations/search-secrets) |
| `yandex-refresh-token` | Yandex Cloud refresh token | `rt1.` | [Yandex Cloud](https://yandex.cloud/en/docs/security/operations/search-secrets) |
| `yandex-oauth-token` | Yandex OAuth token | `y0_`, `y1_`, `y2_`, `y3_`, `y4_`, … | [Yandex Cloud](https://yandex.cloud/en/docs/security/operations/search-secrets) |
| `yandex-captcha-key` | Yandex SmartCaptcha server key | `ysc2_` | [Yandex Cloud](https://yandex.cloud/en/docs/security/operations/search-secrets) |
| `alibaba-access-key-id` | Alibaba Cloud AccessKey ID | `LTAI` | Seen in use |
| `tencent-secret-id` | Tencent Cloud SecretId | `AKID` | Seen in use |
| `dynatrace-token` | Dynatrace token | `dt0` | [Dynatrace](https://docs.dynatrace.com/docs/discover-dynatrace/references/dynatrace-api/basics/dynatrace-api-authentication) |
| `hubspot-token` | HubSpot token | `pat-` | [HubSpot](https://developers.hubspot.com/docs/api/files/files), an example |
| `brevo-key` | Brevo key | `xkeysib-`, `xsmtpsib-` | [Brevo](https://developers.brevo.com/docs/v0-integration), the beginning of API keys; that of SMTP keys: seen in use |
| `mailchimp-key` | Mailchimp API key | `-us` behind 32 other characters | [Mailchimp](https://mailchimp.com/developer/marketing/guides/marketing-api-conventions/) |
| `resend-key` | Resend API key | `re_` | Seen in use |
| `discord-bot-token` | Discord bot token | `MD`, `MT`, `Mj`, `Mz`, `ND`, … | [Discord](https://docs.discord.com/developers/reference), an example. It begins with the number of the bot, in base64 |
| `nuget-key` | NuGet API key | `oy2` | [Microsoft](https://github.com/microsoft/security-utilities/tree/main/GeneratedRegexPatterns) |
| `crates-token` | crates.io token | `cio` | [crates.io](https://github.com/rust-lang/crates.io/blob/main/crates/crates_io_database/src/utils/token.rs) |
| `clojars-token` | Clojars deploy token | `CLOJARS_` | Seen in use |
| `sourcegraph-token` | Sourcegraph token | `sgp_` | [Sourcegraph](https://docs.sourcegraph.com/cli/how-tos/revoking_an_access_token), beginning only |
| `posthog-key` | PostHog secret key | `phs_`, `phx_` | [PostHog](https://posthog.com/docs/api/project-secret-api-keys), beginning only |
| `trello-token` | Trello token | `ATTA` | Seen in use |
| `typeform-token` | Typeform token | `tfp_` | [Typeform](https://www.typeform.com/developers/get-started/personal-access-token/), an example |
| `cursor-key` | Cursor API key | `crsr_` | [Cursor](https://cursor.com/docs/sdk/python), beginning only |
| `elevenlabs-key` | ElevenLabs API key | `sk_` | Seen in use |
| `together-key` | Together AI key | `tgp_v1_` | [Together AI](https://docs.together.ai/docs/api-keys-authentication), beginning only |
| `cerebras-key` | Cerebras API key | `csk-` | Seen in use |
| `tavily-key` | Tavily API key | `tvly-` | [Tavily](https://docs.tavily.com/documentation/quickstart), beginning only |
| `firecrawl-key` | Firecrawl API key | `fc-` | [Firecrawl](https://docs.firecrawl.dev/introduction), beginning only |
| `e2b-key` | E2B API key | `e2b_` | [E2B](https://e2b.dev/docs/quickstart), beginning only |
| `wandb-key` | Weights & Biases API key | `wandb_v1_` | Seen in use |
| `llamacloud-key` | LlamaCloud API key | `llx-` | Seen in use |
| `jina-key` | Jina AI key | `jina_` | Seen in use |
| `bitcoin-key` | private key of a Bitcoin wallet | `5H`, `5J`, `5K`, `Kw`, `Kx`, … | The specification. The checksum has to be right |
| `wallet-master-key` | master key of a wallet | `Uprv`, `Vprv`, `Yprv`, `Zprv`, `tprv`, … | [BIP 32](https://github.com/bitcoin/bips/blob/master/bip-0032.mediawiki). The checksum has to be right |
