function basename(filePath = '') {
  const parts = filePath.split(/[\\/]/).filter(Boolean);
  return parts[parts.length - 1] || '';
}

function inferFormat(filePath = '') {
  const match = filePath.toLowerCase().match(/\.([a-z0-9]+)$/);
  return match ? match[1] : 'csv';
}

export function createDocument(options = {}) {
  const path = options.path ?? '/tmp/mock.csv';
  const tableData = options.tableData ?? [
    ['Name', 'City'],
    ['Ada', 'Berlin'],
    ['Linus', 'Helsinki'],
  ];
  const format = options.format ?? inferFormat(path);
  const activeSheet = options.activeSheet ?? '';
  const loaded = options.loaded ?? !!path;
  return {
    path,
    name: options.name ?? basename(path),
    format,
    delimiter: options.delimiter ?? (format === 'tsv' ? 'tab' : ','),
    encoding: options.encoding ?? 'utf-8',
    readOnly: options.readOnly ?? false,
    sizeBytes: options.sizeBytes ?? JSON.stringify(tableData).length,
    activeSheet,
    loaded,
    tableData,
  };
}

function normalizeWorkbook(workbook) {
  if (!workbook) return null;
  const normalizedSheets = Object.fromEntries(
    Object.entries(workbook.sheets ?? {}).map(([sheetName, doc]) => [
      sheetName,
      createDocument({ ...doc, activeSheet: sheetName, format: doc?.format ?? 'xlsx' }),
    ]),
  );
  return {
    current: workbook.current ?? Object.keys(normalizedSheets)[0] ?? '',
    sheets: normalizedSheets,
  };
}

export function createState(overrides = {}) {
  const document = overrides.document === null
    ? createDocument({ path: '', name: '', loaded: false, tableData: [] })
    : createDocument(overrides.document);
  const workbook = normalizeWorkbook(overrides.workbook);
  const openableFiles = Object.fromEntries(
    Object.entries(overrides.openableFiles ?? {}).map(([filePath, doc]) => [filePath, createDocument(doc)]),
  );
  return {
    document,
    workbook,
    openableFiles,
    importPreviews: overrides.importPreviews ?? {},
    preferences: {
      preferredDelimiter: 'auto',
      preferredEncoding: 'utf-8',
      lastOpenDirectory: '/tmp',
      windowWidth: 1280,
      windowHeight: 800,
      showFileInspector: true,
      ...(overrides.preferences ?? {}),
    },
    recentFiles: overrides.recentFiles ?? [],
    nextSelectedPath: overrides.nextSelectedPath ?? '',
    nextSaveAsPath: overrides.nextSaveAsPath ?? '/tmp/mock-copy.csv',
    confirmDiscardChanges: overrides.confirmDiscardChanges ?? true,
    confirmDiscardCalls: 0,
    clipboardText: '',
    saveCalls: 0,
    saveAsCalls: 0,
    savePayloads: [],
    frontendErrors: [],
    lastOpenedURL: '',
    diagnosticsInfo: {
      logPath: '/tmp/tbl/app.log',
      logDir: '/tmp/tbl',
      privacyNotice: 'Fehlerprotokolle bleiben lokal auf diesem Geraet.',
      ...(overrides.diagnosticsInfo ?? {}),
    },
    appReleaseInfo: {
      version: 'v1.2.3',
      commit: 'abcdef0',
      releaseURL: 'https://example.com/releases',
      isDev: false,
      ...(overrides.appReleaseInfo ?? {}),
    },
    appUpdateInfo: {
      checked: true,
      currentVersion: 'v1.2.3',
      latestVersion: '',
      releaseURL: 'https://example.com/releases',
      publishedAt: '',
      available: false,
      error: '',
      ...(overrides.appUpdateInfo ?? {}),
    },
    externalConflict: overrides.externalConflict ?? { changed: false, message: '' },
  };
}

export async function mountApp(page, overrides = {}, url = '/') {
  const state = createState(overrides);
  await page.addInitScript((inputState) => {
    const clone = (value) => JSON.parse(JSON.stringify(value));
    const state = clone(inputState);
    const listeners = new Map();

    const basename = (filePath = '') => {
      const parts = filePath.split(/[\\/]/).filter(Boolean);
      return parts[parts.length - 1] || '';
    };

    const inferFormat = (filePath = '') => {
      const match = filePath.toLowerCase().match(/\.([a-z0-9]+)$/);
      return match ? match[1] : 'csv';
    };

    const currentDocument = () => {
      if (state.workbook && state.workbook.current) {
        return state.workbook.sheets[state.workbook.current];
      }
      return state.document;
    };

    const setCurrentDocument = (nextDocument) => {
      if (state.workbook && state.workbook.current) {
        state.workbook.sheets[state.workbook.current] = nextDocument;
      } else {
        state.document = nextDocument;
      }
    };

    const buildFileInspector = (doc) => ({
      path: doc.path,
      name: doc.name,
      format: doc.format,
      delimiter: doc.delimiter,
      encoding: doc.encoding,
      activeSheet: doc.activeSheet || (state.workbook?.current ?? ''),
      rowCount: Math.max((doc.tableData?.length ?? 1) - 1, 0),
      columnCount: doc.tableData?.[0]?.length ?? 0,
      readOnly: doc.readOnly,
      sizeBytes: doc.sizeBytes ?? JSON.stringify(doc.tableData ?? []).length,
    });

    const syncState = () => {
      const doc = currentDocument();
      state.currentFile = {
        path: doc.path,
        name: doc.name || basename(doc.path),
        loaded: doc.loaded !== false,
        readOnly: !!doc.readOnly,
      };
      state.fileInspector = buildFileInspector(doc);
      state.sheetInfo = state.workbook
        ? {
            enabled: true,
            current: state.workbook.current,
            sheets: Object.keys(state.workbook.sheets),
          }
        : {
            enabled: false,
            current: '',
            sheets: [],
          };
    };

    const applySavePayload = (payload) => {
      const doc = clone(currentDocument());
      doc.tableData = clone(payload.data);
      doc.sizeBytes = JSON.stringify(doc.tableData).length;
      setCurrentDocument(doc);
      syncState();
    };

    syncState();

    window.__mockState = state;
    window.runtime = {
      OnFileDrop: (callback) => { window.__dropFile = (path) => callback(0, 0, [path]); },
      OnFileDropOff: () => { delete window.__dropFile; },
      ClipboardGetText: async () => state.clipboardText,
      ClipboardSetText: async (text) => {
        state.clipboardText = text;
      },
      BrowserOpenURL: (url) => {
        state.lastOpenedURL = url;
      },
      EventsOnMultiple: (eventName, callback) => {
        const current = listeners.get(eventName) ?? [];
        current.push(callback);
        listeners.set(eventName, current);
        return () => {
          const next = (listeners.get(eventName) ?? []).filter((item) => item !== callback);
          listeners.set(eventName, next);
        };
      },
      EventsOn: (eventName, callback) => window.runtime.EventsOnMultiple(eventName, callback, -1),
      WindowGetSize: async () => ({
        w: state.preferences.windowWidth ?? 1280,
        h: state.preferences.windowHeight ?? 800,
      }),
    };

    window.go = {
      main: {
        App: {
          BuildDiagnosticsReport: async () => [
            'tbl Diagnosebericht',
            `Version: ${state.appReleaseInfo.version}`,
            `Log-Datei: ${state.diagnosticsInfo.logPath}`,
          ].join('\n'),
          CheckForAppUpdate: async () => clone(state.appUpdateInfo),
          ConfirmDiscardChanges: async () => {
            state.confirmDiscardCalls += 1;
            return state.confirmDiscardChanges;
          },
          ForceSaveCSVData: async (payload) => {
            applySavePayload(payload);
          },
          GetAppReleaseInfo: async () => clone(state.appReleaseInfo),
          GetCSVData: async () => clone(currentDocument().tableData ?? []),
          GetCSVDataColumnWidths: async () => {
            const colCount = currentDocument().tableData?.[0]?.length ?? 0;
            return Array.from({ length: colCount }, () => 12);
          },
          GetCSVDataPage: async (start, length) => {
            const tableData = currentDocument().tableData ?? [];
            const headers = clone(tableData[0] ?? []);
            const dataRows = tableData.slice(1);
            return {
              revision: 1,
              start,
              headers,
              data: clone(dataRows.slice(start, start + length)),
              totalRows: dataRows.length,
              columnCount: headers.length,
            };
          },
          GetCurrentFileInfo: async () => clone(state.currentFile),
          GetDiagnosticsInfo: async () => clone(state.diagnosticsInfo),
          GetFileConflictState: async () => clone(state.externalConflict),
          GetFileInspectorInfo: async () => clone(state.fileInspector),
          GetImportPreview: async (filePath) => {
            if (state.importPreviews[filePath]) {
              return clone(state.importPreviews[filePath]);
            }
            const document = state.openableFiles[filePath];
            return {
              rows: clone((document?.tableData ?? []).slice(0, 5)),
              selectedDelimiter: document?.delimiter ?? ',',
              selectedEncoding: document?.encoding ?? 'utf-8',
            };
          },
          GetPreferences: async () => clone(state.preferences),
          GetRecentFiles: async () => clone(state.recentFiles),
          GetSheetInfo: async () => clone(state.sheetInfo),
          LoadSheet: async (sheetName) => {
            state.workbook.current = sheetName;
            syncState();
          },
          LogFrontendError: async (scope, message, details) => {
            state.frontendErrors.push({ scope, message, details });
          },
          OpenDiagnosticsDirectory: async () => {},
          OpenFileWithOptions: async (filePath) => {
            const nextDocument = state.openableFiles[filePath];
            if (!nextDocument) {
              throw new Error(`No mocked file for ${filePath}`);
            }
            state.workbook = null;
            state.document = clone(nextDocument);
            syncState();
            return filePath;
          },
          OpenRecentFile: async (filePath) => {
            const nextDocument = state.openableFiles[filePath];
            if (!nextDocument) {
              throw new Error(`No mocked recent file for ${filePath}`);
            }
            state.workbook = null;
            state.document = clone(nextDocument);
            syncState();
            return filePath;
          },
          ReloadCSV: async () => {
            syncState();
          },
          SaveCSVData: async (payload) => {
            state.saveCalls += 1;
            state.savePayloads.push(clone(payload));
            applySavePayload(payload);
          },
          SaveCSVDataAs: async (payload) => {
            state.saveAsCalls += 1;
            state.savePayloads.push(clone(payload));
            applySavePayload(payload);
            const doc = clone(currentDocument());
            doc.readOnly = false;
            doc.path = state.nextSaveAsPath;
            doc.name = basename(state.nextSaveAsPath);
            doc.format = inferFormat(state.nextSaveAsPath);
            doc.activeSheet = state.workbook?.current ?? '';
            setCurrentDocument(doc);
            syncState();
            return state.nextSaveAsPath;
          },
          SavePreferences: async (nextPreferences) => {
            state.preferences = clone(nextPreferences);
          },
          SelectOpenFile: async () => state.nextSelectedPath,
          SetUnsavedChanges: async (value) => {
            state.hasUnsavedChanges = value;
          },
        },
      },
    };
  }, state);

  await page.goto(url);
}
