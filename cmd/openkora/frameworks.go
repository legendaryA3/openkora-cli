package main

import (
	"fmt"
	"sort"
	"strings"
)

type fileWriter func(relPath, content string) error

func formatExposeLines(exposes map[string]string) string {
	keys := make([]string, 0, len(exposes))
	for k := range exposes {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	lines := make([]string, 0, len(keys))
	for _, k := range keys {
		lines = append(lines, fmt.Sprintf("        %q: %q,", k, exposes[k]))
	}
	return strings.Join(lines, "\n")
}

func scaffoldIndexHTML(writeFile fileWriter, title string) error {
	return writeFile("index.html", fmt.Sprintf(`<!doctype html>
<html lang="en">
  <head>
    <meta charset="UTF-8" />
    <title>%s — OpenKora Plugin</title>
  </head>
  <body>
    <div id="root"></div>
  </body>
</html>
`, title))
}

func scaffoldReactFrontend(writeFile fileWriter, opts ScaffoldOptions, slug, remoteName, pageSlot string, exposes map[string]string) error {
	pkgJSON := fmt.Sprintf(`{
  "name": "@openkora/%s",
  "version": "1.0.0",
  "private": true,
  "type": "module",
  "scripts": {
    "dev": "vite",
    "build": "tsc --noEmit && vite build"
  },
  "dependencies": {
    "@openkora/plugin-sdk": %q,
    "@openkora/tokens": "^0.1.0",
    "@openkora/ui-react": "^0.1.0",
    "react": "^19.0.0",
    "react-dom": "^19.0.0"
  },
  "devDependencies": {
    "@module-federation/vite": "^1.2.1",
    "@types/react": "^19.0.0",
    "@types/react-dom": "^19.0.0",
    "@vitejs/plugin-react": "^4.3.4",
    "typescript": "^5.7.2",
    "vite": "^6.0.7"
  }
}
`, slug, opts.SDKVersion)
	if err := writeFile("package.json", pkgJSON); err != nil {
		return err
	}

	viteCfg := fmt.Sprintf(`import { defineConfig } from 'vite';
import react from '@vitejs/plugin-react';
import { federation } from '@module-federation/vite';

export default defineConfig({
  plugins: [
    react(),
    federation({
      name: %q,
      filename: 'remoteEntry.js',
      exposes: {
%s
      },
      shared: {
        react: { singleton: true, requiredVersion: '^19.0.0' },
        'react-dom': { singleton: true, requiredVersion: '^19.0.0' },
        '@openkora/plugin-sdk': { singleton: true },
      },
    }),
  ],
  build: {
    target: 'esnext',
    outDir: 'dist/frontend',
  },
});
`, remoteName, formatExposeLines(exposes))
	if err := writeFile("vite.config.ts", viteCfg); err != nil {
		return err
	}

	tsconfig := `{
  "compilerOptions": {
    "target": "ES2022",
    "module": "ESNext",
    "moduleResolution": "Bundler",
    "jsx": "react-jsx",
    "strict": true,
    "skipLibCheck": true,
    "noEmit": true
  },
  "include": ["src"]
}
`
	if err := writeFile("tsconfig.json", tsconfig); err != nil {
		return err
	}
	if err := scaffoldIndexHTML(writeFile, opts.Name); err != nil {
		return err
	}

	if _, ok := exposes["./ShellBootstrap"]; ok {
		readPerm := opts.Permissions[0]
		bootstrapTSX := fmt.Sprintf(`import { useEffect } from 'react';
import { emrEventBus, type MenuItemContribution } from '@openkora/plugin-sdk';

const MENU_ITEMS: MenuItemContribution[] = [
  {
    id: '%s:main',
    label: %q,
    target: %q,
    slot: %q,
    permission: %q,
    badge: 'Plugin',
    order: 80,
  },
];

export function ShellBootstrap() {
  useEffect(() => {
    const publish = () => emrEventBus.emit('nav.menu.register', MENU_ITEMS);
    publish();
    const unsub = emrEventBus.subscribe('nav.menu.discover', publish);
    return () => {
      unsub();
      for (const item of MENU_ITEMS) {
        emrEventBus.emit('nav.menu.unregister', { id: item.id });
      }
    };
  }, []);

  return null;
}

export default ShellBootstrap;
`, slug, opts.Name, opts.MenuTarget, pageSlot, readPerm)
		if err := writeFile("src/ShellBootstrap.tsx", bootstrapTSX); err != nil {
			return err
		}
	}

	if _, ok := exposes["./PluginPage"]; ok {
		reqTopic := firstNonEmpty(opts.Subscribe, slug+".requested")
		doneTopic := slug + ".completed"
		pageTSX := fmt.Sprintf(`import React, { useEffect, useState } from 'react';
import { emitEmrEvent, emrEventBus, useCurrentFacility } from '@openkora/plugin-sdk';

export function PluginPage({ contextData }: { contextData?: Record<string, unknown> }) {
  const { facility } = useCurrentFacility();
  const [events, setEvents] = useState<unknown[]>([]);

  useEffect(() => {
    return emrEventBus.subscribe(%q, (evt) => {
      setEvents((prev) => [evt.payload, ...prev.slice(0, 9)]);
    });
  }, []);

  return (
    <div className="space-y-4">
      <div className="rounded-2xl border border-slate-200 bg-white p-5 shadow-xs">
        <div className="flex items-center justify-between gap-2">
          <div>
            <h2 className="text-lg font-bold text-slate-900">%s</h2>
            <p className="text-xs text-slate-500">
              React Plugin · %s · Facility: {facility?.name ?? 'Unknown'} · Route: {String(contextData?.routeId ?? '')}
            </p>
          </div>
          <button
            type="button"
            onClick={() => emitEmrEvent(%q, { source: 'react-ui', timestamp: new Date().toISOString() })}
            className="rounded-lg bg-teal-600 px-3 py-1.5 text-xs font-semibold text-white hover:bg-teal-700"
          >
            Emit Test Event
          </button>
        </div>
      </div>

      <div className="rounded-2xl border border-slate-200 bg-white p-5 shadow-xs">
        <div className="mb-2 text-xs font-bold uppercase tracking-wider text-slate-500">
          Recent %s Events ({events.length})
        </div>
        {events.length === 0 ? (
          <p className="text-xs text-slate-400">No events received yet.</p>
        ) : (
          <pre className="overflow-auto rounded-lg bg-slate-50 p-3 text-xs text-slate-700">
            {JSON.stringify(events, null, 2)}
          </pre>
        )}
      </div>
    </div>
  );
}

export default PluginPage;
`, doneTopic, opts.Name, opts.ID, reqTopic, doneTopic)
		if err := writeFile("src/PluginPage.tsx", pageTSX); err != nil {
			return err
		}
	}

	if _, ok := exposes["./SlotWidget"]; ok {
		widgetTSX := fmt.Sprintf(`import React from 'react';
import { emitEmrEvent, useCurrentFacility } from '@openkora/plugin-sdk';

export function SlotWidget({ contextData }: { contextData?: Record<string, unknown> }) {
  const { facility } = useCurrentFacility();
  return (
    <button
      type="button"
      onClick={() => emitEmrEvent('%s.requested', { facilityId: facility?.id, contextData })}
      className="inline-flex items-center gap-1.5 rounded-lg border border-teal-200 bg-teal-50 px-2.5 py-1 text-xs font-semibold text-teal-800 hover:bg-teal-100"
      title="%s (%s)"
    >
      %s
    </button>
  );
}

export default SlotWidget;
`, slug, opts.Name, opts.ID, opts.Name)
		if err := writeFile("src/SlotWidget.tsx", widgetTSX); err != nil {
			return err
		}
	}

	return nil
}

func scaffoldMountBridgeTypes(writeFile fileWriter) error {
	return writeFile("src/openkora-bridge.ts", `export interface OpenKoraMountBridge {
  user: { id: string; email: string; full_name: string; is_super_admin: boolean } | null;
  facility: { id: string; code: string; name: string } | null;
  apiBaseUrl: string;
  accessToken: string | null;
  invokeCapability: <TReq = unknown, TRes = unknown>(capability: string, payload: TReq) => Promise<TRes>;
  emitEvent: <T = unknown>(topic: string, payload: T) => unknown;
  subscribeEvent: <T = unknown>(topic: string, handler: (event: { topic: string; payload: T }) => void) => () => void;
}

export interface OpenKoraMountProps {
  contextData?: Record<string, unknown>;
  sdk: OpenKoraMountBridge;
}
`)
}

func scaffoldFrameworkBootstrapTS(writeFile fileWriter, opts ScaffoldOptions, slug, pageSlot string) error {
	readPerm := opts.Permissions[0]
	return writeFile("src/ShellBootstrap.ts", fmt.Sprintf(`import type { OpenKoraMountProps } from './openkora-bridge';

const MENU_ITEMS = [
  {
    id: '%s:main',
    label: %q,
    target: %q,
    slot: %q,
    permission: %q,
    badge: 'Plugin',
    order: 80,
  },
];

export function mount(_container: HTMLElement, { sdk }: OpenKoraMountProps) {
  const publish = () => sdk.emitEvent('nav.menu.register', MENU_ITEMS);
  publish();
  const unsub = sdk.subscribeEvent('nav.menu.discover', publish);
  return () => {
    unsub();
    for (const item of MENU_ITEMS) {
      sdk.emitEvent('nav.menu.unregister', { id: item.id });
    }
  };
}
`, slug, opts.Name, opts.MenuTarget, pageSlot, readPerm))
}

func scaffoldVueFrontend(writeFile fileWriter, opts ScaffoldOptions, slug, remoteName, pageSlot string, exposes map[string]string) error {
	pkgJSON := fmt.Sprintf(`{
  "name": "@openkora/%s",
  "version": "1.0.0",
  "private": true,
  "type": "module",
  "scripts": {
    "dev": "vite",
    "build": "vite build"
  },
  "dependencies": {
    "@openkora/tokens": "^0.1.0",
    "@openkora/ui-vue": "^0.1.0",
    "vue": "^3.5.13"
  },
  "devDependencies": {
    "@module-federation/vite": "^1.2.1",
    "@vitejs/plugin-vue": "^5.2.1",
    "typescript": "^5.7.2",
    "vite": "^6.0.7"
  }
}
`, slug)
	if err := writeFile("package.json", pkgJSON); err != nil {
		return err
	}

	viteCfg := fmt.Sprintf(`import { defineConfig } from 'vite';
import vue from '@vitejs/plugin-vue';
import { federation } from '@module-federation/vite';

export default defineConfig({
  plugins: [
    vue(),
    federation({
      name: %q,
      filename: 'remoteEntry.js',
      exposes: {
%s
      },
    }),
  ],
  build: {
    target: 'esnext',
    outDir: 'dist/frontend',
  },
});
`, remoteName, formatExposeLines(exposes))
	if err := writeFile("vite.config.ts", viteCfg); err != nil {
		return err
	}

	tsconfig := `{
  "compilerOptions": {
    "target": "ES2022",
    "module": "ESNext",
    "moduleResolution": "Bundler",
    "strict": true,
    "skipLibCheck": true,
    "noEmit": true
  },
  "include": ["src"]
}
`
	if err := writeFile("tsconfig.json", tsconfig); err != nil {
		return err
	}
	if err := scaffoldIndexHTML(writeFile, opts.Name); err != nil {
		return err
	}
	if err := scaffoldMountBridgeTypes(writeFile); err != nil {
		return err
	}

	if _, ok := exposes["./ShellBootstrap"]; ok {
		if err := scaffoldFrameworkBootstrapTS(writeFile, opts, slug, pageSlot); err != nil {
			return err
		}
	}

	if _, ok := exposes["./PluginPage"]; ok {
		reqTopic := firstNonEmpty(opts.Subscribe, slug+".requested")
		doneTopic := slug + ".completed"
		vueSFC := fmt.Sprintf(`<script setup lang="ts">
import { onMounted, onUnmounted, ref } from 'vue';
import type { OpenKoraMountBridge } from './openkora-bridge';

const props = defineProps<{
  contextData?: Record<string, unknown>;
  sdk: OpenKoraMountBridge;
}>();

const events = ref<unknown[]>([]);
let unsub: (() => void) | null = null;

onMounted(() => {
  unsub = props.sdk.subscribeEvent(%q, (evt) => {
    events.value = [evt.payload, ...events.value.slice(0, 9)];
  });
});

onUnmounted(() => {
  unsub?.();
});

function emitTest() {
  props.sdk.emitEvent(%q, { source: 'vue-ui', timestamp: new Date().toISOString() });
}
</script>

<template>
  <div class="space-y-4">
    <div class="rounded-2xl border border-slate-200 bg-white p-5 shadow-xs">
      <div class="flex items-center justify-between gap-2">
        <div>
          <h2 class="text-lg font-bold text-slate-900">%s</h2>
          <p class="text-xs text-slate-500">
            Vue 3 Plugin · %s · Facility: {{ props.sdk.facility?.name ?? 'Unknown' }}
          </p>
        </div>
        <button
          type="button"
          class="rounded-lg bg-emerald-600 px-3 py-1.5 text-xs font-semibold text-white hover:bg-emerald-700"
          @click="emitTest"
        >
          Emit Test Event
        </button>
      </div>
    </div>

    <div class="rounded-2xl border border-slate-200 bg-white p-5 shadow-xs">
      <div class="mb-2 text-xs font-bold uppercase tracking-wider text-slate-500">
        Recent %s Events ({{ events.length }})
      </div>
      <p v-if="events.length === 0" class="text-xs text-slate-400">No events received yet.</p>
      <pre v-else class="overflow-auto rounded-lg bg-slate-50 p-3 text-xs text-slate-700">{{ JSON.stringify(events, null, 2) }}</pre>
    </div>
  </div>
</template>
`, doneTopic, reqTopic, opts.Name, opts.ID, doneTopic)
		if err := writeFile("src/PluginPage.vue", vueSFC); err != nil {
			return err
		}
		if err := writeFile("src/PluginPage.ts", `import { createApp } from 'vue';
import PluginPage from './PluginPage.vue';
import type { OpenKoraMountProps } from './openkora-bridge';

export function mount(container: HTMLElement, props: OpenKoraMountProps) {
  const app = createApp(PluginPage, { contextData: props.contextData, sdk: props.sdk });
  app.mount(container);
  return () => app.unmount();
}
`); err != nil {
			return err
		}
	}

	if _, ok := exposes["./SlotWidget"]; ok {
		widgetVue := fmt.Sprintf(`<script setup lang="ts">
import type { OpenKoraMountBridge } from './openkora-bridge';

const props = defineProps<{
  contextData?: Record<string, unknown>;
  sdk: OpenKoraMountBridge;
}>();

function trigger() {
  props.sdk.emitEvent('%s.requested', { facilityId: props.sdk.facility?.id, contextData: props.contextData });
}
</script>

<template>
  <button
    type="button"
    class="inline-flex items-center gap-1.5 rounded-lg border border-emerald-200 bg-emerald-50 px-2.5 py-1 text-xs font-semibold text-emerald-800 hover:bg-emerald-100"
    @click="trigger"
  >
    %s
  </button>
</template>
`, slug, opts.Name)
		if err := writeFile("src/SlotWidget.vue", widgetVue); err != nil {
			return err
		}
		if err := writeFile("src/SlotWidget.ts", `import { createApp } from 'vue';
import SlotWidget from './SlotWidget.vue';
import type { OpenKoraMountProps } from './openkora-bridge';

export function mount(container: HTMLElement, props: OpenKoraMountProps) {
  const app = createApp(SlotWidget, { contextData: props.contextData, sdk: props.sdk });
  app.mount(container);
  return () => app.unmount();
}
`); err != nil {
			return err
		}
	}

	return nil
}

func scaffoldAngularFrontend(writeFile fileWriter, opts ScaffoldOptions, slug, remoteName, pageSlot string, exposes map[string]string) error {
	pkgJSON := fmt.Sprintf(`{
  "name": "@openkora/%s",
  "version": "1.0.0",
  "private": true,
  "type": "module",
  "scripts": {
    "dev": "vite",
    "build": "vite build"
  },
  "dependencies": {
    "@openkora/tokens": "^0.1.0",
    "@openkora/ui-angular": "^0.1.0",
    "@angular/common": "^19.0.0",
    "@angular/core": "^19.0.0",
    "@angular/platform-browser": "^19.0.0",
    "rxjs": "^7.8.1",
    "zone.js": "^0.15.0"
  },
  "devDependencies": {
    "@analogjs/vite-plugin-angular": "^1.12.0",
    "@module-federation/vite": "^1.2.1",
    "typescript": "^5.7.2",
    "vite": "^6.0.7"
  }
}
`, slug)
	if err := writeFile("package.json", pkgJSON); err != nil {
		return err
	}

	viteCfg := fmt.Sprintf(`import { defineConfig } from 'vite';
import angular from '@analogjs/vite-plugin-angular';
import { federation } from '@module-federation/vite';

export default defineConfig({
  plugins: [
    angular(),
    federation({
      name: %q,
      filename: 'remoteEntry.js',
      exposes: {
%s
      },
    }),
  ],
  build: {
    target: 'esnext',
    outDir: 'dist/frontend',
  },
});
`, remoteName, formatExposeLines(exposes))
	if err := writeFile("vite.config.ts", viteCfg); err != nil {
		return err
	}

	tsconfig := `{
  "compilerOptions": {
    "target": "ES2022",
    "module": "ESNext",
    "moduleResolution": "Bundler",
    "experimentalDecorators": true,
    "useDefineForClassFields": false,
    "strict": true,
    "skipLibCheck": true,
    "noEmit": true
  },
  "include": ["src"]
}
`
	if err := writeFile("tsconfig.json", tsconfig); err != nil {
		return err
	}
	if err := scaffoldIndexHTML(writeFile, opts.Name); err != nil {
		return err
	}
	if err := scaffoldMountBridgeTypes(writeFile); err != nil {
		return err
	}

	if _, ok := exposes["./ShellBootstrap"]; ok {
		if err := scaffoldFrameworkBootstrapTS(writeFile, opts, slug, pageSlot); err != nil {
			return err
		}
	}

	if _, ok := exposes["./PluginPage"]; ok {
		reqTopic := firstNonEmpty(opts.Subscribe, slug+".requested")
		doneTopic := slug + ".completed"
		compTS := fmt.Sprintf(`import { Component, Input, OnDestroy, OnInit, signal } from '@angular/core';
import { CommonModule } from '@angular/common';
import type { OpenKoraMountBridge } from './openkora-bridge';

@Component({
  selector: 'ok-%s-page',
  standalone: true,
  imports: [CommonModule],
  template: `+"`"+`
    <div class="space-y-4">
      <div class="rounded-2xl border border-slate-200 bg-white p-5 shadow-xs">
        <div class="flex items-center justify-between gap-2">
          <div>
            <h2 class="text-lg font-bold text-slate-900">%s</h2>
            <p class="text-xs text-slate-500">
              Angular Plugin · %s · Facility: {{ sdk?.facility?.name || 'Unknown' }}
            </p>
          </div>
          <button
            type="button"
            (click)="emitTest()"
            class="rounded-lg bg-rose-600 px-3 py-1.5 text-xs font-semibold text-white hover:bg-rose-700"
          >
            Emit Test Event
          </button>
        </div>
      </div>

      <div class="rounded-2xl border border-slate-200 bg-white p-5 shadow-xs">
        <div class="mb-2 text-xs font-bold uppercase tracking-wider text-slate-500">
          Recent %s Events ({{ events().length }})
        </div>
        @if (events().length === 0) {
          <p class="text-xs text-slate-400">No events received yet.</p>
        } @else {
          <pre class="overflow-auto rounded-lg bg-slate-50 p-3 text-xs text-slate-700">{{ events() | json }}</pre>
        }
      </div>
    </div>
  `+"`"+`,
})
export class PluginPageComponent implements OnInit, OnDestroy {
  @Input() contextData?: Record<string, unknown>;
  @Input() sdk?: OpenKoraMountBridge;

  events = signal<unknown[]>([]);
  private unsub?: () => void;

  ngOnInit() {
    this.unsub = this.sdk?.subscribeEvent(%q, (evt) => {
      this.events.update((prev) => [evt.payload, ...prev.slice(0, 9)]);
    });
  }

  ngOnDestroy() {
    this.unsub?.();
  }

  emitTest() {
    this.sdk?.emitEvent(%q, { source: 'angular-ui', timestamp: new Date().toISOString() });
  }
}
`, slug, opts.Name, opts.ID, doneTopic, doneTopic, reqTopic)
		if err := writeFile("src/plugin-page.component.ts", compTS); err != nil {
			return err
		}
		if err := writeFile("src/PluginPage.ts", `import 'zone.js';
import { createComponent } from '@angular/core';
import { createApplication } from '@angular/platform-browser';
import { PluginPageComponent } from './plugin-page.component';
import type { OpenKoraMountProps } from './openkora-bridge';

export function mount(container: HTMLElement, props: OpenKoraMountProps) {
  let destroyed = false;
  let destroyApp: (() => void) | null = null;

  void createApplication().then((appRef) => {
    if (destroyed) {
      appRef.destroy();
      return;
    }
    const compRef = createComponent(PluginPageComponent, {
      environmentInjector: appRef.injector,
      hostElement: container,
    });
    compRef.setInput('contextData', props.contextData);
    compRef.setInput('sdk', props.sdk);
    appRef.attachView(compRef.hostView);
    compRef.changeDetectorRef.detectChanges();
    destroyApp = () => {
      appRef.detachView(compRef.hostView);
      compRef.destroy();
      appRef.destroy();
    };
  });

  return () => {
    destroyed = true;
    destroyApp?.();
  };
}
`); err != nil {
			return err
		}
	}

	if _, ok := exposes["./SlotWidget"]; ok {
		widgetComp := fmt.Sprintf(`import { Component, Input } from '@angular/core';
import type { OpenKoraMountBridge } from './openkora-bridge';

@Component({
  selector: 'ok-%s-widget',
  standalone: true,
  template: `+"`"+`
    <button
      type="button"
      (click)="trigger()"
      class="inline-flex items-center gap-1.5 rounded-lg border border-rose-200 bg-rose-50 px-2.5 py-1 text-xs font-semibold text-rose-800 hover:bg-rose-100"
    >
      %s
    </button>
  `+"`"+`,
})
export class SlotWidgetComponent {
  @Input() contextData?: Record<string, unknown>;
  @Input() sdk?: OpenKoraMountBridge;

  trigger() {
    this.sdk?.emitEvent('%s.requested', { facilityId: this.sdk?.facility?.id, contextData: this.contextData });
  }
}
`, slug, opts.Name, slug)
		if err := writeFile("src/slot-widget.component.ts", widgetComp); err != nil {
			return err
		}
		if err := writeFile("src/SlotWidget.ts", `import 'zone.js';
import { createComponent } from '@angular/core';
import { createApplication } from '@angular/platform-browser';
import { SlotWidgetComponent } from './slot-widget.component';
import type { OpenKoraMountProps } from './openkora-bridge';

export function mount(container: HTMLElement, props: OpenKoraMountProps) {
  let destroyed = false;
  let destroyApp: (() => void) | null = null;

  void createApplication().then((appRef) => {
    if (destroyed) {
      appRef.destroy();
      return;
    }
    const compRef = createComponent(SlotWidgetComponent, {
      environmentInjector: appRef.injector,
      hostElement: container,
    });
    compRef.setInput('contextData', props.contextData);
    compRef.setInput('sdk', props.sdk);
    appRef.attachView(compRef.hostView);
    compRef.changeDetectorRef.detectChanges();
    destroyApp = () => {
      appRef.detachView(compRef.hostView);
      compRef.destroy();
      appRef.destroy();
    };
  });

  return () => {
    destroyed = true;
    destroyApp?.();
  };
}
`); err != nil {
			return err
		}
	}

	return nil
}
