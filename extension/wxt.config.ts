import { fileURLToPath } from 'node:url';
import { defineConfig } from 'wxt';
import { buildEngine } from './engine.mjs';
import { AI_SITES } from './lib/sites';

const FIREFOX_ID = 'claimtag@claimtag.local';

// The extension makes no network request of its own, loads no remote code
// and carries no analytics. Its only way out of the browser is the
// native-messaging bridge to the local vault. "wasm-unsafe-eval" lets it run
// the search for unknown secrets, a WebAssembly module that is in the package.
export default defineConfig({
  // The archive of the sources goes to Mozilla with the Firefox package. A
  // browser test that fails leaves a folder with its text and an account of
  // the page.
  zip: { excludeSources: ['test-results/**', 'playwright-report/**'] },
  manifest: ({ browser }) => ({
    name: 'claimtag',
    description: 'Keeps secrets out of web pages: it masks them as you paste, type, drop or attach.',
    permissions: ['storage', 'nativeMessaging', 'scripting', 'activeTab'],
    host_permissions: AI_SITES,
    optional_host_permissions: ['https://*/*', 'http://*/*'],
    content_security_policy: {
      extension_pages: "script-src 'self' 'wasm-unsafe-eval'; object-src 'none'; connect-src 'none'",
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
    'build:before': () => buildEngine(),
    // The search holds parts of Go's own library. Its licence goes with it.
    'build:publicAssets': (_wxt, files) => {
      for (const name of ['LICENSE', 'NOTICE']) files.push({ absoluteSrc: fileURLToPath(new URL(`../${name}`, import.meta.url)), relativeDest: `${name}.txt` });
    },
    // The test build also runs on the local test page.
    'build:manifestGenerated': (wxt, manifest) => {
      if (wxt.config.mode !== 'test') return;
      for (const cs of manifest.content_scripts ?? []) cs.matches?.push('http://127.0.0.1/*');
      manifest.host_permissions?.push('http://127.0.0.1/*');
    },
  },
});
