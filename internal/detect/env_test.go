package detect

import (
	"strings"
	"testing"
)

// The names below stand in the settings files of widely used programs and
// services, as their own documents print them. The values are made up.

// secretSettings hold a secret.
const secretSettings = `
	PASSWORD DB_PASSWORD DB_PASS DATABASE_PASSWORD POSTGRES_PASSWORD PGPASSWORD MYSQL_PASSWORD MYSQL_ROOT_PASSWORD MYSQL_PWD
	MARIADB_ROOT_PASSWORD MONGO_INITDB_ROOT_PASSWORD REDIS_PASSWORD REDIS_PASS REDISCLI_AUTH RABBITMQ_DEFAULT_PASS ELASTIC_PASSWORD
	KIBANA_PASSWORD CLICKHOUSE_PASSWORD NEO4J_AUTH COUCHDB_PASSWORD INFLUXDB_ADMIN_PASSWORD INFLUX_TOKEN MSSQL_SA_PASSWORD SA_PASSWORD
	ORACLE_PWD LDAP_ADMIN_PASSWORD LDAP_BIND_PASSWORD SMTP_PASSWORD SMTP_PASS EMAIL_HOST_PASSWORD MAIL_PASSWORD EMAIL_SERVER_PASSWORD
	FTP_PASSWORD PROXY_PASSWORD ADMIN_PASSWORD GF_SECURITY_ADMIN_PASSWORD GF_SECURITY_SECRET_KEY KEYCLOAK_ADMIN_PASSWORD KC_DB_PASSWORD
	MINIO_ROOT_PASSWORD MINIO_SECRET_KEY PGADMIN_DEFAULT_PASSWORD WORDPRESS_DB_PASSWORD GITLAB_ROOT_PASSWORD SONAR_JDBC_PASSWORD
	NEXTCLOUD_ADMIN_PASSWORD DISCOURSE_SMTP_PASSWORD PORTAINER_PASSWORD AIRFLOW__CORE__FERNET_KEY AIRFLOW__WEBSERVER__SECRET_KEY
	SUPERSET_SECRET_KEY SENTRY_SECRET_KEY SENTRY_AUTH_TOKEN OTP_SECRET SECRET_KEY_BASE TOTP_VAULT_KEY VAPID_PRIVATE_KEY RAILS_MASTER_KEY
	DEVISE_JWT_SECRET_KEY DJANGO_SECRET_KEY SECRET_KEY FLASK_SECRET_KEY WTF_CSRF_SECRET_KEY APP_KEY APP_SECRET JWT_SECRET JWT_REFRESH_SECRET
	JWT_SIGNING_KEY ACCESS_TOKEN_SECRET REFRESH_TOKEN_SECRET SESSION_SECRET COOKIE_SECRET COOKIE_KEY AUTH_SECRET NEXTAUTH_SECRET
	BETTER_AUTH_SECRET CLERK_SECRET_KEY AUTH0_CLIENT_SECRET AUTH0_SECRET OKTA_CLIENT_SECRET OIDC_CLIENT_SECRET SAML_PRIVATE_KEY
	GOOGLE_CLIENT_SECRET GITHUB_CLIENT_SECRET GITHUB_SECRET DISCORD_CLIENT_SECRET FACEBOOK_APP_SECRET TWITTER_CONSUMER_SECRET
	TWITTER_ACCESS_TOKEN_SECRET LINKEDIN_CLIENT_SECRET APPLE_PRIVATE_KEY AZURE_CLIENT_SECRET AZURE_STORAGE_KEY AZURE_STORAGE_ACCOUNT_KEY
	ARM_CLIENT_SECRET ARM_ACCESS_KEY AWS_SECRET_ACCESS_KEY AWS_SESSION_TOKEN S3_SECRET_KEY S3_SECRET S3_SECRET_ACCESS_KEY R2_SECRET_ACCESS_KEY
	B2_APPLICATION_KEY SPACES_SECRET WASABI_SECRET_KEY CLOUDFLARE_API_TOKEN CF_API_KEY CLOUDFLARE_TUNNEL_TOKEN TUNNEL_TOKEN TS_AUTHKEY
	DIGITALOCEAN_ACCESS_TOKEN DO_API_TOKEN HCLOUD_TOKEN LINODE_TOKEN VULTR_API_KEY OVH_APPLICATION_SECRET OVH_CONSUMER_KEY HEROKU_API_KEY
	FLY_API_TOKEN VERCEL_TOKEN NETLIFY_AUTH_TOKEN RAILWAY_TOKEN RENDER_API_KEY SUPABASE_SERVICE_ROLE_KEY SUPABASE_ACCESS_TOKEN SUPABASE_JWT_SECRET
	SERVICE_ROLE_KEY DASHBOARD_PASSWORD FIREBASE_PRIVATE_KEY FIREBASE_TOKEN FIREBASE_SERVICE_ACCOUNT_KEY PLANETSCALE_PASSWORD TURSO_AUTH_TOKEN
	NEON_API_KEY UPSTASH_REDIS_REST_TOKEN KV_REST_API_TOKEN BLOB_READ_WRITE_TOKEN CONVEX_DEPLOY_KEY OPENAI_API_KEY OPENAI_KEY ANTHROPIC_API_KEY
	CLAUDE_API_KEY GEMINI_API_KEY GOOGLE_API_KEY GOOGLE_GENERATIVE_AI_API_KEY MISTRAL_API_KEY COHERE_API_KEY GROQ_API_KEY DEEPSEEK_API_KEY
	XAI_API_KEY PERPLEXITY_API_KEY TOGETHER_API_KEY FIREWORKS_API_KEY OPENROUTER_API_KEY REPLICATE_API_TOKEN HUGGINGFACE_TOKEN HF_TOKEN
	HUGGING_FACE_HUB_TOKEN ELEVENLABS_API_KEY ASSEMBLYAI_API_KEY DEEPGRAM_API_KEY PINECONE_API_KEY WEAVIATE_API_KEY QDRANT_API_KEY
	LANGCHAIN_API_KEY LANGSMITH_API_KEY LANGFUSE_SECRET_KEY TAVILY_API_KEY SERPAPI_API_KEY SERPER_API_KEY EXA_API_KEY FIRECRAWL_API_KEY
	STRIPE_SECRET_KEY STRIPE_API_KEY STRIPE_WEBHOOK_SECRET STRIPE_SIGNING_SECRET PAYPAL_CLIENT_SECRET PAYPAL_SECRET BRAINTREE_PRIVATE_KEY
	RAZORPAY_KEY_SECRET RAZORPAY_SECRET PAYTM_MERCHANT_KEY SQUARE_ACCESS_TOKEN ADYEN_API_KEY MOLLIE_API_KEY LEMONSQUEEZY_API_KEY
	PADDLE_API_KEY PLAID_SECRET COINBASE_API_SECRET BINANCE_API_SECRET BINANCE_SECRET_KEY KRAKEN_PRIVATE_KEY WALLET_PRIVATE_KEY
	DEPLOYER_PRIVATE_KEY PRIVATE_KEY ETHERSCAN_API_KEY ALCHEMY_API_KEY INFURA_API_KEY INFURA_PROJECT_SECRET
	SENDGRID_API_KEY SENDGRID_KEY MAILGUN_API_KEY MAILGUN_SECRET MAILCHIMP_API_KEY POSTMARK_TOKEN POSTMARK_SERVER_TOKEN RESEND_API_KEY
	BREVO_API_KEY SPARKPOST_SECRET MAILJET_SECRET_KEY TWILIO_AUTH_TOKEN TWILIO_API_SECRET VONAGE_API_SECRET NEXMO_SECRET MSG91_AUTH_KEY
	SLACK_BOT_TOKEN SLACK_SIGNING_SECRET SLACK_APP_TOKEN SLACK_CLIENT_SECRET DISCORD_TOKEN DISCORD_BOT_TOKEN TELEGRAM_BOT_TOKEN TELEGRAM_TOKEN
	TELEGRAM_API_HASH API_HASH TG_API_HASH WHATSAPP_TOKEN LINE_CHANNEL_SECRET LINE_CHANNEL_ACCESS_TOKEN VK_TOKEN YANDEX_CLIENT_SECRET
	PUSHER_APP_SECRET ABLY_API_KEY ALGOLIA_ADMIN_KEY ALGOLIA_ADMIN_API_KEY ALGOLIA_WRITE_KEY MEILI_MASTER_KEY MEILISEARCH_KEY TYPESENSE_API_KEY
	CLOUDINARY_API_SECRET IMAGEKIT_PRIVATE_KEY MUX_TOKEN_SECRET CONTENTFUL_MANAGEMENT_TOKEN CONTENTFUL_ACCESS_TOKEN SANITY_API_TOKEN
	SANITY_API_WRITE_TOKEN STRAPI_API_TOKEN API_TOKEN_SALT TRANSFER_TOKEN_SALT ADMIN_JWT_SECRET APP_KEYS DIRECTUS_SECRET NOTION_TOKEN
	NOTION_API_KEY AIRTABLE_API_KEY AIRTABLE_PAT LINEAR_API_KEY JIRA_API_TOKEN CONFLUENCE_TOKEN ASANA_TOKEN TRELLO_TOKEN HUBSPOT_API_KEY
	HUBSPOT_ACCESS_TOKEN SALESFORCE_CLIENT_SECRET SALESFORCE_SECURITY_TOKEN ZENDESK_API_TOKEN INTERCOM_ACCESS_TOKEN SHOPIFY_API_SECRET
	SHOPIFY_ACCESS_TOKEN SHOPIFY_ADMIN_API_ACCESS_TOKEN WOOCOMMERCE_CONSUMER_SECRET N8N_ENCRYPTION_KEY N8N_BASIC_AUTH_PASSWORD
	PLAUSIBLE_SECRET_KEY_BASE HASH_SALT HASH_KEY HASH_SECRET HASH_TOKEN ADMIN_TOKEN VAULTWARDEN_ADMIN_TOKEN YUBICO_SECRET_KEY VAULT_TOKEN VAULT_UNSEAL_KEY CONSUL_HTTP_TOKEN
	NOMAD_TOKEN DOPPLER_TOKEN INFISICAL_TOKEN OP_SERVICE_ACCOUNT_TOKEN BW_CLIENTSECRET BW_PASSWORD SOPS_AGE_KEY RESTIC_PASSWORD BORG_PASSPHRASE
	DUPLICACY_PASSWORD GPG_PASSPHRASE GPG_PRIVATE_KEY SSH_PRIVATE_KEY DEPLOY_KEY DEPLOY_TOKEN ANSIBLE_VAULT_PASSWORD ANSIBLE_BECOME_PASSWORD
	GITHUB_TOKEN GH_TOKEN GH_PAT GITHUB_PAT GITHUB_APP_PRIVATE_KEY GITHUB_WEBHOOK_SECRET GITLAB_TOKEN GITLAB_PRIVATE_TOKEN CI_JOB_TOKEN
	CI_REGISTRY_PASSWORD BITBUCKET_APP_PASSWORD AZURE_DEVOPS_EXT_PAT NPM_TOKEN NODE_AUTH_TOKEN PYPI_TOKEN PYPI_API_TOKEN TWINE_PASSWORD
	CARGO_REGISTRY_TOKEN NUGET_API_KEY RUBYGEMS_API_KEY GEM_HOST_API_KEY DOCKER_PASSWORD DOCKERHUB_TOKEN COSIGN_PASSWORD CODECOV_TOKEN SONAR_TOKEN
	SNYK_TOKEN CIRCLE_TOKEN TRAVIS_TOKEN BUILDKITE_AGENT_TOKEN PULUMI_ACCESS_TOKEN PULUMI_CONFIG_PASSPHRASE TF_TOKEN_app_terraform_io TF_VAR_db_password
	DATADOG_API_KEY DD_API_KEY DD_APP_KEY NEW_RELIC_LICENSE_KEY HONEYCOMB_API_KEY GRAFANA_API_KEY LOGTAIL_SOURCE_TOKEN PAGERDUTY_TOKEN
	MIXPANEL_SECRET AMPLITUDE_SECRET_KEY SEGMENT_WRITE_KEY POSTHOG_PERSONAL_API_KEY ROLLBAR_ACCESS_TOKEN BUGSNAG_API_KEY
	MAPBOX_SECRET_TOKEN HERE_API_KEY OPENWEATHER_API_KEY OPENWEATHERMAP_APPID_KEY RECAPTCHA_SECRET_KEY RECAPTCHA_SECRET TURNSTILE_SECRET_KEY
	HCAPTCHA_SECRET CRON_SECRET REVALIDATE_SECRET REVALIDATION_TOKEN PREVIEW_SECRET INTERNAL_API_KEY INTERNAL_API_SECRET SERVICE_TOKEN WEBHOOK_SECRET
	ENCRYPTION_KEY ENCRYPTION_SECRET MASTER_KEY DATA_ENCRYPTION_KEY FIELD_ENCRYPTION_KEY AES_KEY HMAC_SECRET SIGNING_SECRET LICENSE_KEY
	KEYSTORE_PASSWORD KEY_PASSWORD TRUSTSTORE_PASSWORD ANDROID_KEYSTORE_PASSWORD MATCH_PASSWORD FASTLANE_PASSWORD
	FASTLANE_APPLE_APPLICATION_SPECIFIC_PASSWORD APP_STORE_CONNECT_API_KEY EXPO_TOKEN CODEPUSH_ACCESS_KEY ROUTER_PASSWORD WIFI_PASSWORD
	HASS_TOKEN MQTT_PASSWORD PLEX_TOKEN VPN_PASSWORD WIREGUARD_PRIVATE_KEY OPENVPN_PASSWORD BASIC_AUTH_PASSWORD HTTP_BASIC_AUTH
	AUTH_KEY SECURE_AUTH_KEY LOGGED_IN_KEY NONCE_KEY AUTH_SALT SECURE_AUTH_SALT LOGGED_IN_SALT NONCE_SALT PASSWORD_ADMIN TOKEN_GITHUB PASSWORD_1`

// otherSettings hold no secret, or one that is public on purpose, even when
// the value looks as if a program had made it.
const otherSettings = `
	APP_NAME APP_ENV APP_URL NODE_ENV PORT HOST LOG_LEVEL DB_HOST DB_PORT DB_NAME DB_USER DB_USERNAME POSTGRES_USER POSTGRES_DB BUILD_ID
	BUILD_NUMBER GIT_SHA GIT_COMMIT COMMIT_SHA VERCEL_GIT_COMMIT_SHA RELEASE DEPLOYMENT_ID INSTANCE_ID TENANT_ID AZURE_TENANT_ID
	AZURE_CLIENT_ID GOOGLE_CLIENT_ID GITHUB_CLIENT_ID AUTH0_CLIENT_ID AUTH0_DOMAIN AUTH0_AUDIENCE AUTH_URL NEXTAUTH_URL OIDC_ISSUER
	OIDC_CLIENT_ID TWILIO_ACCOUNT_SID CLOUDFLARE_ACCOUNT_ID CLOUDFLARE_ZONE_ID CF_ACCOUNT_ID S3_BUCKET S3_BUCKET_NAME AWS_REGION
	AWS_DEFAULT_REGION ALGOLIA_APP_ID FIREBASE_PROJECT_ID FIREBASE_APP_ID FIREBASE_MESSAGING_SENDER_ID GA_MEASUREMENT_ID GTM_ID
	NEXT_PUBLIC_API_KEY NEXT_PUBLIC_SUPABASE_ANON_KEY NEXT_PUBLIC_POSTHOG_KEY STRIPE_PUBLISHABLE_KEY STRIPE_PUBLIC_KEY VAPID_PUBLIC_KEY
	RECAPTCHA_SITE_KEY TURNSTILE_SITE_KEY HCAPTCHA_SITEKEY JWT_PUBLIC_KEY SSH_PUBLIC_KEY PUBLIC_KEY RAZORPAY_KEY_ID APPLE_KEY_ID APPLE_TEAM_ID
	SSH_KEY_PATH KEY_FILE TLS_KEY_FILE PRIVATE_KEY_PATH PASSWORD_FILE POSTGRES_PASSWORD_FILE SECRET_NAME SECRET_ARN TOKEN_URL TOKEN_ENDPOINT
	TOKEN_TTL ACCESS_TOKEN_TTL JWT_EXPIRES JWT_ALGORITHM JWT_ISSUER JWT_AUDIENCE PASSWORD_MIN_LENGTH PASSWORD_RESET_TIMEOUT MAX_TOKENS
	OPENAI_MAX_TOKENS CSRF_TRUSTED_ORIGINS CSRF_COOKIE_NAME SESSION_COOKIE_NAME SESSION_DRIVER API_KEY_HEADER API_KEY_NAME CACHE_KEY_PREFIX
	KEY_PREFIX KEYCLOAK_CLIENT_ID KEYCLOAK_REALM KEYBOARD_LAYOUT AUTHOR AUTHOR_EMAIL TOKENIZER_PATH TOKENIZERS_PARALLELISM MONKEY MONKEY_PATCH
	CHECKSUM IMAGE_DIGEST CONTENT_HASH FILE_HASH ASSET_HASH COMPASS_MODE BYPASS_CACHE PASSTHROUGH PASSENGER_APP_ENV AUTHENTICATION_BACKENDS
	PRIVATE_NETWORK_CIDR ENABLE_AUTH REQUIRE_PASSWORD IS_PRIVATE USE_TOKENS SHOW_PASSWORD PASSWORD_HASH ENCRYPTED_PASSWORD`

func TestSettingsOfRealPrograms(t *testing.T) {
	values := map[string]string{
		"a key":             "Xk29sLq8Rz41mPwT7vBn3cYd6HfJ0gQe5uAi",
		"hexadecimal":       "b7e23ec29af22b0b4e41da31e868d572",
		"with signs":        "u8#Kz!q2Vw$m9Lp@Xe4R",
		"for a person":      "Nutmeg!Harbor72",
		"a word and digits": "nutmeg-harbor-72",
	}
	files := []string{".env", "config/.env.production", ".env.test", "deploy.env"}
	for _, name := range strings.Fields(secretSettings) {
		for kind, v := range values {
			c, weak := mentions(words(name), true)
			if strong, _, _ := classify(words(name)); strong == notSecret && weak && kind == "a word and digits" {
				continue // KEY=user-profile-72: the name says too little
			} else if strong == notSecret && c == notSecret {
				t.Errorf("%s: the name says nothing", name)
				break
			}
			if !Offered(name, v) {
				t.Errorf("%s=%q (%s) is not offered to be moved into a vault", name, v, kind)
			}
			for _, file := range files {
				line := name + "=" + v + "\n"
				got := Search([]byte("PORT=80\n"+line+"DEBUG=1\n"), Options{Name: file})
				if len(got) != 1 || got[0].Sure < Likely || got[0].Line != 2 || !strings.Contains(v, string([]byte("PORT=80\n" + line)[got[0].Start:got[0].End])) {
					t.Errorf("%s: %s=%q (%s): %+v", file, name, v, kind, got)
				}
			}
		}
	}
	for _, name := range strings.Fields(otherSettings) {
		for kind, v := range values {
			if got := Search([]byte(name+"="+v+"\n"), Options{Name: ".env"}); len(got) > 0 && got[0].Sure >= Likely {
				t.Errorf("%s=%q (%s) was taken for a secret: %+v", name, v, kind, got)
			}
			if Offered(name, v) {
				t.Errorf("%s=%q (%s) is offered to be moved into a vault", name, v, kind)
			}
		}
	}
	t.Logf("%d names of secrets, %d of other settings", len(strings.Fields(secretSettings)), len(strings.Fields(otherSettings)))
}

// Bad passwords and numbers in a real .env file open the door as well as good
// ones do. What stands there before somebody fills it in does not.
func TestSettingsThatAreEasyToMiss(t *testing.T) {
	for _, v := range []string{"supersecret", "supersecretkey", "password123", "my-secret-key", "local-dev-secret", "84739201", "847392017465", "hunter2hunter2",
		"harbor nutmeg", "s3cr3t", "letmein", "<angle>brackets9", "a#b#c#d9", "Blue.42.Fox", "my.secret.pass", "db.shop.internal", "2026-12-27", "pa$$word-of-old", "Üñïçødé-wort"} {
		for _, name := range []string{"DB_PASSWORD", "ADMIN_PASSWORD_PROD"} {
			if got := Search([]byte(name+"="+v+"\n"), Options{Name: ".env"}); len(got) != 1 || got[0].Sure < Likely || got[0].End-got[0].Start != len(v) {
				t.Errorf("%s=%q: %+v", name, v, got)
			}
		}
		if _, ok := Assigned("DB_PASSWORD", v); !ok {
			t.Errorf("DB_PASSWORD=%q as a single setting", v)
		}
	}
	for _, v := range []string{"supersecret", "password123", "84739201", "s3cr3t", "nutmeg"} {
		line := "DATABASE_URL=postgres://app:" + v + "@db.example/shop\n"
		if got := Search([]byte(line), Options{Name: ".env"}); len(got) != 1 || got[0].Sure < Likely || got[0].Under != "DATABASE_URL" {
			t.Errorf("%s: %+v", line, got)
		}
	}
	for _, v := range []string{"", "changeme", "ChangeMe123", "<your password>", "your-password-here", "${OTHER}", "$OTHER", "xxxxxxxxxxxx", "********", "TODO", "password",
		"postgres", "example-password", "ctag_0123456789abcdefghijklmnop", "op://vault/item/field", "true", "https://shop.test/x", "/run/secrets/db",
		"secretref:db-password", "aaaaaaaaaaaa", "replace-me-please", "{{ db_password }}", "vault:secret/data/db#password"} {
		if got := Search([]byte("DB_PASSWORD="+v+"\n"), Options{Name: ".env"}); len(got) > 0 && got[0].Sure >= Likely {
			t.Errorf("DB_PASSWORD=%q was taken for a secret: %+v", v, got)
		}
	}
	// A file that is an example says so in its name.
	if got := Search([]byte("DB_PASSWORD=supersecret\nAPI_KEY=Xk29sLq8Rz41mPwT7vBn3cYd6HfJ0gQe5uAi\n"), Options{Name: ".env.example"}); len(got) == 0 || got[0].Sure > Possible {
		t.Errorf(".env.example: %+v", got)
	}
	// Keys and salts as WordPress makes them, in its own settings file.
	wp := `k|3J9x{Q2 vLm8~PzR5tW;b7YcN4*dFg6HsA1e^Ui0oZ)rTxK_w2q@M8nB!v5L&y9` // 64 signs
	for _, name := range []string{"AUTH_KEY", "SECURE_AUTH_KEY", "LOGGED_IN_KEY", "NONCE_KEY", "AUTH_SALT", "SECURE_AUTH_SALT", "LOGGED_IN_SALT", "NONCE_SALT"} {
		line := "define( '" + name + "', '" + wp + "' );\n"
		if got := Search([]byte(line), Options{Name: "wp-config.php"}); len(got) != 1 || got[0].Sure < Likely || got[0].End-got[0].Start != len(wp) {
			t.Errorf("%s in wp-config.php: %+v", name, got)
		}
	}
}

// A private key is one find from its first line to its last, however the
// lines are held together, and words about private keys are none.
func TestPrivateKeysInEveryDress(t *testing.T) {
	first, last := "-----BEGIN "+"PRIVATE KEY-----", "-----END "+"PRIVATE KEY-----"
	lines := []string{
		"MIIEvQIBADANBgkqhkiG9w0BAQEFAASCBKcwggSjAgEAAoIBAQFAKE7Zp2Kx9Vb4",
		"Nw8Rt6Ym3Lc5Hd1SgFAKEq7Zp2Kx9Vb4Nw8Rt6Ym3Lc5Hd1Sg+/x8Vb4Nw8Rt6Ym",
		"Kx9Vb4Nw8Rt6Ym3Lc5Hd1SgFAKE",
	}
	all := append(append([]string{first}, lines...), last)
	quoted := make([]string, len(all))
	for i, l := range all {
		quoted[i] = `"` + l + `\n"`
	}
	for name, c := range map[string]struct{ file, text, end string }{
		"plain":             {"key.pem", strings.Join(all, "\n") + "\n", last},
		"CRLF":              {"key.pem", strings.Join(all, "\r\n") + "\r\n", last},
		"one line":          {".env", `FIREBASE_PRIVATE_KEY="` + strings.Join(all, `\n`) + `\n"` + "\n", last + `\n`},
		"with spaces":       {"ci.yml", "key: " + strings.Join(all, " ") + "\n", last},
		"JSON":              {"account.json", `{"private_key": "` + strings.Join(all, `\n`) + `\n", "client_email": "x@y.test"}`, last},
		"YAML block":        {"values.yaml", "tls:\n  key: |\n    " + strings.Join(all, "\n    ") + "\nport: 80\n", last},
		"pieces of Go":      {"key.go", "const key = " + strings.Join(quoted, " +\n\t") + "\n", last},
		"pieces of Java":    {"Key.java", "String key = " + strings.Join(quoted, "\n    + ") + ";\n", last},
		"a comment":         {"notes.sh", "# " + strings.Join(all, "\n# ") + "\n", last},
		"XML":               {"key.xml", "<key>" + strings.Join(all, "&#10;") + "</key>\n", last},
		"Markdown quote":    {"notes.md", "> " + strings.Join(all, "\n> ") + "\n", last},
		"a cut log":         {"build.log", "loading " + strings.Join(all[:3], "\n") + "\n\n[10:22:01] done\n", lines[1]},
		"one line, cut":     {"build.log", "loading " + strings.Join(all[:3], `\n`) + "\n", lines[1]},
		"a certificate too": {"both.pem", "-----BEGIN CERTIFICATE-----\nMIIDdzCCAl+gAwIBAgIEAgAAuTANBgkqhkiG9w0BAQUFADBaMQswCQYDVQQGEwJJ\n-----END CERTIFICATE-----\n" + strings.Join(all, "\n") + "\n", last},
	} {
		var keys []Find
		for _, f := range Search([]byte(c.text), Options{Name: c.file, Depth: DefaultDepth}) {
			if f.Sure >= Likely {
				keys = append(keys, f)
			}
		}
		if len(keys) != 1 || keys[0].Sure != Certain || keys[0].Rule != "format/private-key" {
			t.Errorf("%s: %+v", name, keys)
			continue
		}
		if got := c.text[keys[0].Start:keys[0].End]; !strings.HasPrefix(got, first) || !strings.HasSuffix(got, c.end) {
			t.Errorf("%s: the find is %q", name, got)
		}
	}
	for name, text := range map[string]string{
		"a comment":      "// well, such as the spaces of \"-----BEGIN " + "PRIVATE KEY\".\nconst shortFormat = 64\n\n// beginnings returns the few texts of which every match of pattern begins\n// with one, and whether a match also has to begin where a word begins\n",
		"a document":     "The file begins with `" + first + "` and ends with `" + last + "`. Everything between the two lines is the key in base64, without a password.\n",
		"a placeholder":  "key: |\n  " + first + "\n  MIIEvQIBADANBg...\n  " + last + "\n",
		"a placeholder2": "PRIVATE_KEY=\"" + first + "\\nYOUR PRIVATE KEY GOES HERE AND NOWHERE ELSE\\n" + last + "\\n\"\n",
		"a program":      "if !strings.HasPrefix(s, \"" + first + "\") || !strings.HasSuffix(s, \"" + last + "\") {\n\treturn errNotAKey\n}\n",
	} {
		for _, f := range Search([]byte(text), Options{Name: "x.go"}) {
			if f.Sure >= Likely {
				t.Errorf("%s was taken for a key: %+v", name, f)
			}
		}
	}
}
