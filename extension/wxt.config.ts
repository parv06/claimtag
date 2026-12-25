import { defineConfig } from 'wxt';
import { AI_SITES } from './lib/sites';

const FIREFOX_ID = 'claimtag@claimtag.local';

// The extension makes no network request of its own, loads no remote code
// and carries no analytics. Its only way out of the browser is the
// native-messaging bridge to the local vault.
export default defineConfig({
  manifest: ({ browser }) => ({
    name: 'claimtag',
    description: 'Masks known secrets as you paste, type or drop them into a web page.',
    permissions: ['storage', 'nativeMessaging', 'scripting', 'activeTab'],
    host_permissions: AI_SITES,
    optional_host_permissions: ['https://*/*', 'http://*/*'],
    content_security_policy: {
      extension_pages: "script-src 'self'; object-src 'none'; connect-src 'none'",
    },
    // Firefox needs a fixed id, which is also the name the vault bridge
    // allows, and a statement that the extension collects no data.
    ...(browser === 'firefox'
      ? {
          browser_specific_settings: {
            gecko: { id: FIREFOX_ID, strict_min_version: '128.0', data_collection_permissions: { required: ['none'] } },
          },
        }
      : {}),
  }),
  hooks: {
    // The test build also runs on the local test page.
    'build:manifestGenerated': (wxt, manifest) => {
      if (wxt.config.mode !== 'test') return;
      for (const cs of manifest.content_scripts ?? []) cs.matches?.push('http://127.0.0.1/*');
      manifest.host_permissions?.push('http://127.0.0.1/*');
    },
  },
});
