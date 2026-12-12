<script>
  import { onMount, tick } from 'svelte';
  import { Plus } from 'lucide-svelte';
  import {
    BuildDiagnosticsReport,
    CheckForAppUpdate,
    ConfirmDiscardChanges,
    ForceSaveCSVData,
    GetAppReleaseInfo,
    GetCurrentFileInfo,
    GetCSVDataColumnWidths,
    GetCSVDataPage,
    GetDiagnosticsInfo,
    GetFileInspectorInfo,
    GetFileConflictState,
    GetImportPreview,
    GetPreferences,
    GetRecentFiles,
    GetSheetInfo,
    LoadSheet,
    LogFrontendError,
    OpenDiagnosticsDirectory,
    OpenFileWithOptions,
    OpenRecentFile,
    ReloadCSV,
    SaveCSVData,
    SavePreferences,
    SelectOpenFile,
    SaveCSVDataAs,
    SetUnsavedChanges
  } from '../wailsjs/go/main/App.js'
  import { BrowserOpenURL, ClipboardGetText, ClipboardSetText, EventsOn, OnFileDrop, OnFileDropOff, WindowGetSize } from '../wailsjs/runtime/runtime.js';
  import { createPastePlan, formatClipboardTable, parseClipboardTable } from './lib/clipboardTable.js';
  import { createUndoRedoStack } from './lib/undoRedo.js';
  import ContextMenu from './components/ContextMenu.svelte';
  import SearchBar from './components/SearchBar.svelte';
  import StatusBar from './components/StatusBar.svelte';
  import FloatingToolbar from './components/FloatingToolbar.svelte';

  const history = createUndoRedoStack();

  let csvData = [];
  let columnWidths = [];
  let headers = [];
  let hiddenColumns = new Set();
  let frozenColumnCount = 0;
  let editingHeaderCol = -1;
  let editingHeaderValue = '';
  let resizingColumn = null;
  let loadingTasks = 0;
  let statusMessage = 'Bereit';
  let statusType = 'info';
  let saveFlash = false;
  let tableContainer;
  let recentFiles = [];
  let currentFile = { path: '', name: '', loaded: false, readOnly: false };
  let fileInspector = {
    path: '',
    name: '',
    format: '',
    delimiter: '',
    encoding: '',
    activeSheet: '',
    rowCount: 0,
    columnCount: 0,
    readOnly: false,
    sizeBytes: 0,
  };
  let sheetInfo = { enabled: false, current: '', sheets: [] };
  let documentRevision = 0;
  let documentEpoch = 0;
  let columnOrigins = [];
  let originalRowCount = 0;
  let originalHeaderLength = 0;
  let fileBusy = false;
  let previewRequest = 0;
  let importDialog = {
    visible: false,
    path: '',
    options: { delimiter: 'auto', customDelimiter: '', encoding: 'utf-8' },
    previewRows: [],
    loading: false,
    error: '',
  };
  let importPreviewTimer = null;
  let windowPrefTimer = null;
  let externalConflict = { changed: false, message: '' };
  let conflictDialog = { visible: false, action: 'save', message: '' };
  let preferences = {
    preferredDelimiter: 'auto',
    preferredEncoding: 'utf-8',
    lastOpenDirectory: '',
    windowWidth: 0,
    windowHeight: 0,
    showFileInspector: true,
  };
  let preferencesDraft = { ...preferences };
  let preferencesDialogVisible = false;
  let progressState = {
    active: false,
    label: '',
    detail: '',
    current: 0,
    total: 0,
    cancellable: false,
    cancelRequested: false,
  };
  let appReleaseInfo = {
    version: 'dev',
    commit: 'local',
    releaseURL: 'https://github.com/Rasalas/tbl/releases',
    isDev: true,
  };
  let appUpdateInfo = {
    checked: false,
    currentVersion: 'dev',
    latestVersion: '',
    releaseURL: 'https://github.com/Rasalas/tbl/releases',
    publishedAt: '',
    available: false,
    error: '',
  };
  let diagnosticsInfo = {
    logPath: '',
    logDir: '',
    privacyNotice: '',
  };
  const filterModes = [
    { value: 'contains', label: 'Text enthält' },
    { value: 'equals', label: 'Text ist gleich' },
    { value: 'empty', label: 'Ist leer' },
    { value: 'not-empty', label: 'Ist nicht leer' },
    { value: 'gt', label: 'Zahl >' },
    { value: 'gte', label: 'Zahl >=' },
    { value: 'lt', label: 'Zahl <' },
    { value: 'lte', label: 'Zahl <=' },
  ];
  let columnFilters = {};
  let filterEditor = { visible: false, x: 0, y: 0, colIndex: -1, mode: 'contains', value: '' };

  // Virtual Scroll
  const ROW_HEIGHT = 29;
  const BUFFER_ROWS = 10;
  const PAGE_SIZE = 250;
  let scrollTop = 0;
  let containerHeight = 600;
  let loadedPages = new Set();
  let pendingPages = new Map();
  let isAllRowsLoaded = false;

  // Neue Variablen für die Zellauswahl
  let selectedCell = { row: -1, col: -1 };
  let selectionAnchor = { row: -1, col: -1 };
  let selectionFocus = { row: -1, col: -1 };
  let selectionMouseActive = false;
  let selectionManagedUpdate = false;
  let lastSelectedCellKey = '-1:-1';
  let editingCell = { row: -1, col: -1 };
  let originalValue = '';
  let editingValue = '';
  let selectedRowId = null;
  let selectedRowIsDeleted = false;
  let canAddRow = false;
  let canRemoveRow = false;

  // Stabiler Frontend-Schlüssel pro Zeile, damit Insert/Delete keine Indizes zerbrechen.
  let rowIds = [];
  let nextRowId = 1;
  let modifiedCells = new Set(); // Format: "rowId,col"
  let deletedRowIds = new Set(); // Format: "rowId"
  let newRowIds = new Set(); // Format: "rowId"

  function createRowId() {
    const id = `row-${nextRowId}`;
    nextRowId += 1;
    return id;
  }

  function getSelectionRange(anchor, focus) {
    if (anchor.row < 0 || anchor.col < 0 || focus.row < 0 || focus.col < 0) return null;
    return {
      startRow: Math.min(anchor.row, focus.row),
      endRow: Math.max(anchor.row, focus.row),
      startCol: Math.min(anchor.col, focus.col),
      endCol: Math.max(anchor.col, focus.col),
    };
  }

  function setSingleCellSelection(rowIndex, colIndex) {
    selectionManagedUpdate = true;
    selectionAnchor = { row: rowIndex, col: colIndex };
    selectionFocus = { row: rowIndex, col: colIndex };
    selectedCell = { row: rowIndex, col: colIndex };
  }

  function setSelectedRange(anchorRow, anchorCol, focusRow, focusCol) {
    selectionManagedUpdate = true;
    selectionAnchor = { row: anchorRow, col: anchorCol };
    selectionFocus = { row: focusRow, col: focusCol };
    selectedCell = { row: focusRow, col: focusCol };
  }

  function setRowSelection(rowIndex) {
    selectionManagedUpdate = true;
    selectionAnchor = { row: rowIndex, col: -1 };
    selectionFocus = { row: rowIndex, col: -1 };
    selectedCell = { row: rowIndex, col: -1 };
  }

  function isCellInSelection(rowIndex, colIndex) {
    if (!selectionRange) return selectedCell.row === rowIndex && selectedCell.col === colIndex;
    return (
      rowIndex >= selectionRange.startRow &&
      rowIndex <= selectionRange.endRow &&
      colIndex >= selectionRange.startCol &&
      colIndex <= selectionRange.endCol
    );
  }

  function isSelectionAnchorCell(rowIndex, colIndex) {
    return selectionAnchor.row === rowIndex && selectionAnchor.col === colIndex && !!selectionRange;
  }

  function rowIdAt(rowIndex) {
    if (rowIndex < 0 || rowIndex >= rowIds.length) return null;
    return rowIds[rowIndex];
  }

  function formatByteSize(sizeBytes) {
    const value = Number(sizeBytes ?? 0);
    if (!Number.isFinite(value) || value <= 0) return '0 B';
    const units = ['B', 'KB', 'MB', 'GB'];
    let current = value;
    let unitIndex = 0;
    while (current >= 1024 && unitIndex < units.length - 1) {
      current /= 1024;
      unitIndex += 1;
    }
    return `${current >= 10 || unitIndex === 0 ? current.toFixed(0) : current.toFixed(1)} ${units[unitIndex]}`;
  }

  function columnLetter(colIndex) {
    let current = colIndex + 1;
    let result = '';
    while (current > 0) {
      const rem = (current - 1) % 26;
      result = String.fromCharCode(65 + rem) + result;
      current = Math.floor((current - 1) / 26);
    }
    return result;
  }

  function visibleColumnPosition(actualColIndex) {
    return visibleColumnIndices.indexOf(actualColIndex);
  }

  function firstVisibleColumn() {
    return visibleColumnIndices[0] ?? -1;
  }

  function lastVisibleColumn() {
    return visibleColumnIndices[visibleColumnIndices.length - 1] ?? -1;
  }

  function nearestVisibleColumn(actualColIndex) {
    if (visibleColumnIndices.length === 0) return -1;
    if (visibleColumnIndices.includes(actualColIndex)) return actualColIndex;
    const left = [...visibleColumnIndices].reverse().find((colIndex) => colIndex < actualColIndex);
    if (left !== undefined) return left;
    return firstVisibleColumn();
  }

  function nextVisibleColumn(actualColIndex, delta) {
    if (visibleColumnIndices.length === 0) return -1;
    const currentPos = visibleColumnPosition(actualColIndex);
    if (currentPos < 0) {
      return delta >= 0 ? firstVisibleColumn() : lastVisibleColumn();
    }
    const nextPos = Math.max(0, Math.min(currentPos + delta, visibleColumnIndices.length - 1));
    return visibleColumnIndices[nextPos];
  }

  function isFrozenVisibleColumn(visiblePos) {
    return visiblePos >= 0 && visiblePos < frozenColumnCount;
  }

  function stickyOffsetForVisibleColumn(visiblePos) {
    let offset = 44;
    for (let i = 0; i < visiblePos; i += 1) {
      const actualIndex = visibleColumnIndices[i];
      offset += Math.max(columnWidths[actualIndex] ?? 10, 6) * 9 + 25;
    }
    return offset;
  }

  function cellKey(rowIndex, colIndex) {
    const rowId = rowIdAt(rowIndex);
    return rowId ? `${rowId},${colIndex}` : '';
  }

  function clearModifiedForRow(rowId) {
    if (!rowId) return;
    const prefix = `${rowId},`;
    for (const key of modifiedCells) {
      if (key.startsWith(prefix)) {
        modifiedCells.delete(key);
      }
    }
  }

  function normalizedFilterValue(value) {
    return String(value ?? '').trim().toLowerCase();
  }

  function matchesColumnFilter(cellValue, filter) {
    const value = String(cellValue ?? '');
    const normalizedValue = normalizedFilterValue(value);
    const normalizedNeedle = normalizedFilterValue(filter?.value);

    switch (filter?.mode) {
      case 'contains':
        return normalizedNeedle === '' || normalizedValue.includes(normalizedNeedle);
      case 'equals':
        return normalizedValue === normalizedNeedle;
      case 'empty':
        return normalizedValue === '';
      case 'not-empty':
        return normalizedValue !== '';
      case 'gt':
      case 'gte':
      case 'lt':
      case 'lte': {
        const numericValue = Number(value);
        const numericNeedle = Number(filter?.value);
        if (!normalizedValue || !normalizedNeedle || !Number.isFinite(numericValue) || !Number.isFinite(numericNeedle)) return false;
        if (filter.mode === 'gt') return numericValue > numericNeedle;
        if (filter.mode === 'gte') return numericValue >= numericNeedle;
        if (filter.mode === 'lt') return numericValue < numericNeedle;
        return numericValue <= numericNeedle;
      }
      default:
        return true;
    }
  }

  function filteredIndices(rows, filters) {
    const entries = Object.entries(filters);
    return rows.flatMap((row, index) =>
      row && entries.every(([col, filter]) => matchesColumnFilter(row[col] ?? '', filter)) ? [index] : []
    );
  }

  function actualRowForDisplayIndex(displayIndex) {
    if (displayIndex < 0 || displayIndex >= filteredRowIndices.length) return -1;
    return filteredRowIndices[displayIndex];
  }

  function displayIndexForActualRow(rowIndex) {
    return filteredRowIndices.indexOf(rowIndex);
  }

  // Virtual Scroll — reactive computations
  $: totalRows = csvData.length + 1;
  $: allRowIndices = rowIds.map((_, index) => index);
  $: filteredRowIndices = Object.keys(columnFilters).length ? filteredIndices(csvData, columnFilters) : allRowIndices;
  $: visibleRowCount = filteredRowIndices.length;
  $: visibleColumnIndices = headers
    .map((_, index) => index)
    .filter((colIndex) => !hiddenColumns.has(colIndex));
  $: visibleColumnCount = visibleColumnIndices.length;
  $: progressPercent = progressState.total > 0 ? Math.round((progressState.current / progressState.total) * 100) : 0;
  $: datasetPartiallyLoaded = csvData.length > 0 && !isAllRowsLoaded;
  $: isLoading = loadingTasks > 0;
  $: visibleCount = Math.ceil(containerHeight / ROW_HEIGHT) + 1;
  $: rawStart = Math.floor(scrollTop / ROW_HEIGHT);
  $: visibleStart = Math.max(0, rawStart - BUFFER_ROWS);
  $: visibleEnd = Math.min(visibleRowCount, rawStart + visibleCount + BUFFER_ROWS);
  $: visibleRows = Array.from({ length: Math.max(0, visibleEnd - visibleStart) }, (_, offset) => {
    const displayIndex = visibleStart + offset;
    const index = filteredRowIndices[displayIndex];
    return {
      index,
      displayIndex,
      row: csvData[index] ?? placeholderRow(),
      loaded: Array.isArray(csvData[index]),
    };
  });
  $: topSpacerHeight = visibleStart * ROW_HEIGHT;
  $: bottomSpacerHeight = Math.max(0, (visibleRowCount - visibleEnd) * ROW_HEIGHT);

  $: selectedRowId = rowIds[selectedCell.row] ?? null;
  $: canAddRow = !!selectedRowId && !deletedRowIds.has(selectedRowId);
  $: canRemoveRow = !!selectedRowId;
  $: selectedRowIsDeleted = !!selectedRowId && deletedRowIds.has(selectedRowId);
  $: selectionRange = getSelectionRange(selectionAnchor, selectionFocus);
  $: selectionLabel =
    selectedCell.row >= 0 && selectedCell.col === -1
      ? `Zeile ${selectedCell.row + 1}`
      : selectionRange && (selectionRange.startRow !== selectionRange.endRow || selectionRange.startCol !== selectionRange.endCol)
        ? `R${selectionRange.startRow + 1} C${selectionRange.startCol + 1} - R${selectionRange.endRow + 1} C${selectionRange.endCol + 1}`
        : selectedCell.row >= 0 && selectedCell.col >= 0
          ? `R${selectedCell.row + 1} C${selectedCell.col + 1}`
          : '-';
  $: modifiedCount = modifiedCells.size;
  $: deletedCount = deletedRowIds.size;
  $: newCount = newRowIds.size;
  $: hasUnsavedChanges = recordedChanges || (editingCell.row >= 0 && editingValue !== originalValue)
    || (editingHeaderCol >= 0 && editingHeaderValue !== headers[editingHeaderCol]);
  let recordedChanges = false;
  let unsavedSync = Promise.resolve();
  let lastUnsavedChanges = false;
  let undoCountVal = 0;
  let redoCountVal = 0;

  $: {
    const currentKey = `${selectedCell.row}:${selectedCell.col}`;
    if (currentKey !== lastSelectedCellKey) {
      if (!selectionManagedUpdate) {
        selectionAnchor = { ...selectedCell };
        selectionFocus = { ...selectedCell };
      }
      lastSelectedCellKey = currentKey;
      selectionManagedUpdate = false;
    }
  }

  $: if (hasUnsavedChanges !== lastUnsavedChanges) {
    lastUnsavedChanges = hasUnsavedChanges;
    unsavedSync = unsavedSync.then(() => SetUnsavedChanges(hasUnsavedChanges))
      .catch((error) => reportClientError('table.unsaved', error));
  }

  $: if (visibleEnd > visibleStart && !isAllRowsLoaded) {
    void ensureVisibleRangeLoaded(visibleStart, visibleEnd).catch((error) => setStatus(String(error), 'error'));
  }

  $: if (selectedCell.col >= 0 && visibleColumnCount > 0 && !hiddenColumns.has(selectedCell.col)) {
    // keep current visible cell selection
  } else if (selectedCell.col >= 0 && visibleColumnCount > 0) {
    setSingleCellSelection(selectedCell.row, nearestVisibleColumn(selectedCell.col));
  }

  function refreshUndoCount() {
    recordedChanges = history.hasChanges();
    undoCountVal = history.undoCount();
    redoCountVal = history.redoCount();
  }

  function buildSavePayload() {
    const header = [...headers];
    while (fileInspector.format !== 'xlsx' && header.length > originalHeaderLength && header.at(-1) === '' && columnOrigins[header.length - 1] >= originalHeaderLength) header.pop();
    const data = [header];
    const trackOrigins = fileInspector.format === 'json' || fileInspector.format === 'xlsx';
    const rowOrigins = trackOrigins ? [] : null;
    for (let index = 0; index < csvData.length; index += 1) {
      if (deletedRowIds.has(rowIds[index])) continue;
      if (!rowLoaded(index)) throw new Error('Die Tabelle ist noch nicht vollständig geladen.');
      data.push(csvData[index]);
      if (trackOrigins) {
        const origin = Number(rowIds[index].slice(4)) - 1;
        rowOrigins.push(origin < originalRowCount ? origin : -1);
      }
    }
    return { data, deletedRows: [], rowOrigins, columnOrigins: columnOrigins.slice(0, header.length), revision: documentRevision };
  }

  async function refreshFileContext() {
    [currentFile, recentFiles, sheetInfo, externalConflict, fileInspector, preferences] = await Promise.all([
      GetCurrentFileInfo(),
      GetRecentFiles(),
      GetSheetInfo(),
      GetFileConflictState(),
      GetFileInspectorInfo(),
      GetPreferences(),
    ]);
    preferencesDraft = { ...preferences };
  }

  function clearEditorState() {
    documentEpoch += 1;
    documentRevision = 0;
    columnOrigins = [];
    columnFilters = {};
    handleSearchClose();
    closeFilterEditor();
    closeCtxMenu();
    closeGotoRow();
    scrollTop = 0;
    tableContainer?.scrollTo(0, 0);
    csvData = [];
    headers = [];
    rowIds = [];
    columnWidths = [];
    hiddenColumns = new Set();
    frozenColumnCount = 0;
    editingHeaderCol = -1;
    editingHeaderValue = '';
    resizingColumn = null;
    nextRowId = 1;
    loadedPages = new Set();
    pendingPages = new Map();
    isAllRowsLoaded = false;
    selectedCell = { row: -1, col: -1 };
    selectionAnchor = { row: -1, col: -1 };
    selectionFocus = { row: -1, col: -1 };
    selectionMouseActive = false;
    editingCell = { row: -1, col: -1 };
    modifiedCells = new Set();
    deletedRowIds = new Set();
    newRowIds = new Set();
    history.clear();
    refreshUndoCount();
  }

  async function reloadLoadedFile(statusMessage = 'Datei geladen', status = 'success') {
    clearEditorState();
    if (!await loadData()) return;
    await refreshFileContext();
    setStatus(statusMessage, status);
  }

  function isPreviewableImportPath(filePath) {
    return /\.(csv|tsv|txt)$/i.test(filePath ?? '');
  }

  function closeImportDialog() {
    previewRequest += 1;
    if (importPreviewTimer) {
      clearTimeout(importPreviewTimer);
      importPreviewTimer = null;
    }
    importDialog = {
      visible: false,
      path: '',
      options: { delimiter: 'auto', customDelimiter: '', encoding: 'utf-8' },
      previewRows: [],
      loading: false,
      error: '',
    };
  }

  async function refreshAppReleaseInfo() {
    appReleaseInfo = await GetAppReleaseInfo();
  }

  async function refreshAppUpdateInfo(showStatus = false) {
    try {
      appUpdateInfo = await CheckForAppUpdate();
      if (showStatus && appUpdateInfo.error) {
        setStatus(appUpdateInfo.error, 'error');
      } else if (showStatus && appUpdateInfo.checked) {
        setStatus(appUpdateInfo.available ? `Update ${appUpdateInfo.latestVersion} verfügbar` : 'App ist aktuell', 'info');
      }
    } catch (error) {
      await reportClientError('release.check_update', error);
      if (showStatus) {
        setStatus('Update-Prüfung fehlgeschlagen', 'error');
      }
    }
  }

  async function refreshDiagnosticsInfo() {
    diagnosticsInfo = await GetDiagnosticsInfo();
  }

  function openReleasePage() {
    const targetURL = appUpdateInfo.releaseURL || appReleaseInfo.releaseURL;
    if (!targetURL) return;
    BrowserOpenURL(targetURL);
  }

  async function reportClientError(scope, error) {
    const message = error instanceof Error ? error.message : String(error ?? 'Unbekannter Fehler');
    const details = error instanceof Error ? (error.stack ?? '') : '';
    console.error(scope, error);
    try {
      await LogFrontendError(scope, message, details);
    } catch (loggingError) {
      console.error('Fehler beim Schreiben ins Diagnoseprotokoll:', loggingError);
    }
  }

  async function copyDiagnosticsReport() {
    try {
      const report = await BuildDiagnosticsReport();
      await ClipboardSetText(report);
      setStatus('Diagnosebericht in die Zwischenablage kopiert', 'success');
    } catch (error) {
      await reportClientError('diagnostics.copy_report', error);
      setStatus('Diagnosebericht konnte nicht kopiert werden', 'error');
    }
  }

  async function openDiagnosticsFolder() {
    try {
      await OpenDiagnosticsDirectory();
      setStatus('Log-Ordner geoeffnet', 'success');
    } catch (error) {
      await reportClientError('diagnostics.open_directory', error);
      setStatus('Log-Ordner konnte nicht geoeffnet werden', 'error');
    }
  }

  function openPreferencesDialog() {
    preferencesDraft = { ...preferences };
    preferencesDialogVisible = true;
  }

  function closePreferencesDialog() {
    preferencesDialogVisible = false;
  }

  async function persistPreferences(nextPreferences, statusMessageText = 'Einstellungen gespeichert') {
    await SavePreferences(nextPreferences);
    preferences = { ...nextPreferences };
    preferencesDraft = { ...nextPreferences };
    setStatus(statusMessageText, 'success');
  }

  async function handleSavePreferences() {
    await persistPreferences({
      ...preferences,
      preferredDelimiter: preferencesDraft.preferredDelimiter || 'auto',
      preferredEncoding: preferencesDraft.preferredEncoding || 'utf-8',
      showFileInspector: preferencesDraft.showFileInspector,
      lastOpenDirectory: preferences.lastOpenDirectory,
      windowWidth: preferences.windowWidth,
      windowHeight: preferences.windowHeight,
    });
    closePreferencesDialog();
  }

  function scheduleWindowPreferenceSave() {
    if (windowPrefTimer) {
      clearTimeout(windowPrefTimer);
    }
    windowPrefTimer = setTimeout(async () => {
      windowPrefTimer = null;
      try {
        const size = await WindowGetSize();
        const nextPreferences = {
          ...preferences,
          windowWidth: size.w,
          windowHeight: size.h,
        };
        await SavePreferences(nextPreferences);
        preferences = nextPreferences;
        preferencesDraft = { ...preferencesDraft, windowWidth: size.w, windowHeight: size.h };
      } catch (error) {
        await reportClientError('preferences.save_window_size', error);
      }
    }, 350);
  }

  async function refreshImportPreview() {
    if (!importDialog.path) return;
    const request = ++previewRequest;
    importDialog = { ...importDialog, loading: true, error: '' };
    try {
      const preview = await GetImportPreview(importDialog.path, importDialog.options);
      if (request !== previewRequest) return;
      importDialog = {
        ...importDialog,
        loading: false,
        previewRows: preview.rows ?? [],
        options: {
          delimiter: importDialog.options.delimiter || preview.selectedDelimiter || 'auto',
          customDelimiter: importDialog.options.customDelimiter,
          encoding: importDialog.options.encoding || preview.selectedEncoding || 'utf-8',
        },
      };
    } catch (error) {
      if (request !== previewRequest) return;
      importDialog = { ...importDialog, loading: false, error: String(error), previewRows: [] };
    }
  }

  function scheduleImportPreviewRefresh() {
    previewRequest += 1;
    importDialog = { ...importDialog, loading: true };
    if (importPreviewTimer) {
      clearTimeout(importPreviewTimer);
    }
    importPreviewTimer = setTimeout(() => {
      importPreviewTimer = null;
      void refreshImportPreview();
    }, 120);
  }

  async function openImportDialog(filePath) {
    closeImportDialog();
    const nextOptions = {
      delimiter: /\.tsv$/i.test(filePath) && preferences.preferredDelimiter === 'auto'
        ? 'tab'
        : (preferences.preferredDelimiter || 'auto'),
      customDelimiter: '',
      encoding: preferences.preferredEncoding || 'utf-8',
    };
    importDialog = {
      visible: true,
      path: filePath,
      options: nextOptions,
      previewRows: [],
      loading: true,
      error: '',
    };
    await refreshImportPreview();
  }

  async function confirmImportOpen() {
    if (fileBusy || importDialog.loading || importDialog.error) return;
    try {
      fileBusy = true;
      await unsavedSync;
      const path = await OpenFileWithOptions(importDialog.path, importDialog.options);
      if (path) {
        closeImportDialog();
        await reloadLoadedFile();
      }
    } catch (error) {
      await reportClientError('import.confirm_open', error);
      importDialog = { ...importDialog, error: String(error) };
    } finally {
      fileBusy = false;
    }
  }

  function closeConflictDialog() {
    conflictDialog = { visible: false, action: 'save', message: '' };
  }

  async function refreshExternalConflictState() {
    externalConflict = await GetFileConflictState();
  }

  async function maybeOpenConflictDialog(action) {
    await refreshExternalConflictState();
    if (!externalConflict.changed) return false;
    conflictDialog = {
      visible: true,
      action,
      message: externalConflict.message || 'Die geöffnete Datei wurde außerhalb der App geändert.',
    };
    return true;
  }

  function handleConflictOverwrite() {
    closeConflictDialog();
    return saveDocument('overwrite');
  }

  async function handleConflictReload() {
    if (fileBusy) return;
    fileBusy = true;
    closeConflictDialog();
    try {
      await ReloadCSV();
      await reloadLoadedFile('Externe Änderungen geladen', 'info');
    } catch (error) {
      await reportClientError('conflict.reload', error);
      setStatus(`Neuladen fehlgeschlagen: ${String(error)}`, 'error');
    } finally {
      fileBusy = false;
    }
  }

  function beginLoading() {
    loadingTasks += 1;
  }

  function endLoading() {
    loadingTasks = Math.max(0, loadingTasks - 1);
  }

  function beginProgress(label, total, detail = '', cancellable = true) {
    progressState = {
      active: true,
      label,
      detail,
      current: 0,
      total,
      cancellable,
      cancelRequested: false,
    };
  }

  function updateProgress(current, detail = progressState.detail) {
    progressState = { ...progressState, current, detail };
  }

  function endProgress() {
    progressState = {
      active: false,
      label: '',
      detail: '',
      current: 0,
      total: 0,
      cancellable: false,
      cancelRequested: false,
    };
  }

  function cancelActiveProgress() {
    if (!progressState.active || !progressState.cancellable) return;
    progressState = { ...progressState, cancelRequested: true, detail: 'Breche Vorgang ab …' };
  }

  function rowLoaded(rowIndex) {
    return Array.isArray(csvData[rowIndex]);
  }

  function placeholderRow() {
    return Array.from({ length: headers.length }, () => '');
  }

  function pageStartForRow(rowIndex) {
    return Math.floor(rowIndex / PAGE_SIZE) * PAGE_SIZE;
  }

  function applyPage(page) {
    if (page.revision !== documentRevision || page.totalRows !== csvData.length) {
      throw new Error('Die Tabelle hat sich während des Ladens geändert.');
    }
    for (let i = 0; i < page.data.length; i++) {
      csvData[page.start + i] = [...(page.data[i] ?? [])];
    }
  }

  async function loadPage(start) {
    if (isAllRowsLoaded || start < 0 || start >= csvData.length) return;
    if (loadedPages.has(start)) return;
    if (pendingPages.has(start)) {
      await pendingPages.get(start);
      return;
    }

    const epoch = documentEpoch;
    const requests = pendingPages;
    const request = (async () => {
      beginLoading();
      try {
        const page = await GetCSVDataPage(start, PAGE_SIZE);
        if (epoch !== documentEpoch) return;
        applyPage(page);
        loadedPages = new Set([...loadedPages, start]);
      } finally {
        requests.delete(start);
        endLoading();
      }
    })();

    pendingPages.set(start, request);
    await request;
  }

  async function ensureRangeLoaded(start, end) {
    if (csvData.length === 0) return;
    const safeStart = Math.max(0, start);
    const safeEnd = Math.min(csvData.length, end);
    const jobs = [];
    for (let rowIndex = pageStartForRow(safeStart); rowIndex < safeEnd; rowIndex += PAGE_SIZE) {
      jobs.push(loadPage(pageStartForRow(rowIndex)));
    }
    await Promise.all(jobs);
  }

  async function ensureVisibleRangeLoaded(startDisplayIndex, endDisplayIndex) {
    if (filteredRowIndices.length === 0) return;
    const safeStart = Math.max(0, startDisplayIndex);
    const safeEnd = Math.min(filteredRowIndices.length, endDisplayIndex);
    if (safeEnd <= safeStart) return;

    let minRow = Number.POSITIVE_INFINITY;
    let maxRow = -1;
    for (let displayIndex = safeStart; displayIndex < safeEnd; displayIndex += 1) {
      const rowIndex = filteredRowIndices[displayIndex];
      if (rowIndex < 0) continue;
      minRow = Math.min(minRow, rowIndex);
      maxRow = Math.max(maxRow, rowIndex);
    }

    if (maxRow >= 0 && Number.isFinite(minRow)) {
      await ensureRangeLoaded(minRow, maxRow + 1);
    }
  }

  async function ensureAllRowsLoaded(status = 'Lade vollständigen Datensatz …') {
    if (isAllRowsLoaded || csvData.length === 0) return true;

    if (progressState.active) return false;
    const epoch = documentEpoch;
    const pageStarts = [];
    for (let start = 0; start < csvData.length; start += PAGE_SIZE) {
      if (!loadedPages.has(start)) {
        pageStarts.push(start);
      }
    }
    if (pageStarts.length === 0) {
      isAllRowsLoaded = true;
      return true;
    }

    beginProgress(status, pageStarts.length, '0% geladen');
    setStatus(status, 'info');
    try {
      for (let index = 0; index < pageStarts.length; index += 1) {
        if (progressState.cancelRequested) {
          setStatus(`${status} abgebrochen`, 'info');
          return false;
        }
        await loadPage(pageStarts[index]);
        if (epoch !== documentEpoch || progressState.cancelRequested) {
          setStatus('Vorgang abgebrochen', 'info');
          return false;
        }
        const completed = index + 1;
        updateProgress(completed, `${Math.round((completed / pageStarts.length) * 100)}% geladen`);
      }
      isAllRowsLoaded = true;
      return true;
    } catch (error) {
      setStatus(`Laden fehlgeschlagen: ${String(error)}`, 'error');
      return false;
    } finally {
      endProgress();
    }
  }

  function rowIndexById(id) {
    return rowIds.indexOf(id);
  }

  function recordAction(action) {
    history.push(action);
    refreshUndoCount();
  }

  function findNextActiveRow(startIndex) {
    for (let i = startIndex; i < rowIds.length; i++) {
      const id = rowIds[i];
      if (id && !deletedRowIds.has(id)) return i;
    }
    for (let i = startIndex - 1; i >= 0; i--) {
      const id = rowIds[i];
      if (id && !deletedRowIds.has(id)) return i;
    }
    return -1;
  }

  function insertRowAt(insertIndex, skipRecord = false) {
    const clampedIndex = Math.max(0, Math.min(insertIndex, csvData.length));
    const newRow = new Array(headers.length).fill('');
    const newCsvData = [...csvData];
    const updatedRowIds = [...rowIds];
    const newRowId = createRowId();

    newCsvData.splice(clampedIndex, 0, newRow);
    updatedRowIds.splice(clampedIndex, 0, newRowId);
    csvData = newCsvData;
    rowIds = updatedRowIds;

    const nextNewRowIds = new Set(newRowIds);
    nextNewRowIds.add(newRowId);
    newRowIds = nextNewRowIds;

    if (!skipRecord) {
      recordAction({ type: 'row_insert', rowId: newRowId, index: clampedIndex, data: [...newRow] });
    }

    selectedCell = { row: clampedIndex, col: 0 };
    return newRowId;
  }

  function setStatus(message, type = 'info') {
    statusMessage = message;
    statusType = type;
  }

  function guardReadOnly(message = 'Datei ist im Nur-Lese-Modus geöffnet') {
    if (!currentFile.readOnly) return false;
    setStatus(message, 'info');
    return true;
  }

  async function loadData() {
    const epoch = documentEpoch;
    try {
      beginLoading();
      const [firstPage, widths] = await Promise.all([GetCSVDataPage(0, PAGE_SIZE), GetCSVDataColumnWidths()]);
      if (epoch !== documentEpoch) return false;
      documentRevision = firstPage.revision;
      originalRowCount = firstPage.totalRows;
      headers = [...(firstPage.headers ?? [])];
      originalHeaderLength = headers.length;
      while (headers.length < firstPage.columnCount) headers.push('');
      columnOrigins = headers.map((_, index) => index);
      columnWidths = headers.map((_, index) => widths[index] ?? 10);
      csvData = new Array(firstPage.totalRows).fill(null);
      applyPage(firstPage);
      if (firstPage.totalRows > 0) {
        nextRowId = 1;
        rowIds = Array.from({ length: firstPage.totalRows }, () => createRowId());
      } else {
        rowIds = [];
      }
      loadedPages = firstPage.totalRows > 0 ? new Set([0]) : new Set();
      pendingPages = new Map();
      isAllRowsLoaded = firstPage.totalRows <= PAGE_SIZE;

      deletedRowIds = new Set();
      newRowIds = new Set();
      modifiedCells = new Set();

      setStatus(firstPage.totalRows > PAGE_SIZE ? 'Erste Daten geladen, weitere Zeilen bei Bedarf' : 'Daten geladen', 'success');
      return true;
    } catch (error) {
      await reportClientError('table.load_data', error);
      setStatus(`Laden fehlgeschlagen: ${String(error)}`, 'error');
    } finally {
      endLoading();
    }
  }

  function handleScroll() {
    if (!tableContainer) return;
    scrollTop = tableContainer.scrollTop;

    // Commit edit if the row scrolled out of view
    if (editingCell.row >= 0) {
      const position = displayIndexForActualRow(editingCell.row);
      if (position < scrollTop / ROW_HEIGHT - BUFFER_ROWS || position >= scrollTop / ROW_HEIGHT + visibleCount + BUFFER_ROWS) {
        commitCellEdit(editingCell.row, editingCell.col);
        editingCell = { row: -1, col: -1 };
      }
    }
  }

  function handleCellClick(rowIndex, colIndex, extend = false) {
    if (extend && selectionAnchor.row >= 0 && selectionAnchor.col >= 0) {
      setSelectedRange(selectionAnchor.row, selectionAnchor.col, rowIndex, colIndex);
      return;
    }
    setSingleCellSelection(rowIndex, colIndex);
  }

  function handleRowSelect(rowIndex) {
    setRowSelection(rowIndex);
  }

  function handleCellMouseDown(event, rowIndex, colIndex) {
    if (event.button !== 0) return;
    selectionMouseActive = true;
    handleCellClick(rowIndex, colIndex, event.shiftKey);
  }

  function handleCellMouseEnter(event, rowIndex, colIndex) {
    if (!selectionMouseActive || (event.buttons & 1) === 0) return;
    if (selectionAnchor.col < 0) {
      setSingleCellSelection(rowIndex, colIndex);
      return;
    }
    setSelectedRange(selectionAnchor.row, selectionAnchor.col, rowIndex, colIndex);
  }

  function handleCellDoubleClick(rowIndex, colIndex, value) {
    if (guardReadOnly()) return;
    if (!rowLoaded(rowIndex)) return;
    const rowId = rowIdAt(rowIndex);
    if (rowId && deletedRowIds.has(rowId)) return;
    editingCell = { row: rowIndex, col: colIndex };
    originalValue = value;
    editingValue = value;
    // Warten auf das nächste Tick, damit das Input-Feld existiert
    tick().then(() => {
      const input = document.querySelector('.editing-cell input');
      if (input) {
        input.focus();
        input.select();
      }
    });
  }

  function handleCellKeyActivate(event, rowIndex, colIndex, value) {
    if (isTextInputTarget(event.target)) return;
    if (event.key === 'Enter') {
      event.preventDefault();
      handleCellDoubleClick(rowIndex, colIndex, value);
      return;
    }
    if (event.key === ' ') {
      event.preventDefault();
      handleCellClick(rowIndex, colIndex);
    }
  }

  function startHeaderRename(colIndex) {
    if (currentFile.generatedHeaders) {
      setStatus('JSON-Arrays haben keine gespeicherten Spaltennamen.', 'info');
      return;
    }
    if (guardReadOnly('Spaltennamen lassen sich im Nur-Lese-Modus nicht ändern')) return;
    editingHeaderCol = colIndex;
    editingHeaderValue = headers[colIndex] ?? '';
    tick().then(() => {
      const input = document.querySelector('.header-edit-input');
      if (input instanceof HTMLInputElement) {
        input.focus();
        input.select();
      }
    });
  }

  function commitHeaderRename(colIndex) {
    if (colIndex !== editingHeaderCol || colIndex < 0 || colIndex >= headers.length) return;
    const nextValue = String(editingHeaderValue ?? '').trim();
    editingHeaderCol = -1;
    editingHeaderValue = '';
    if (!nextValue || nextValue === headers[colIndex]) return;
    const previous = headers[colIndex];
    headers = [...headers.slice(0, colIndex), nextValue, ...headers.slice(colIndex + 1)];
    recordAction({ type: 'column_rename', colIndex, oldHeader: previous, newHeader: nextValue });
    setStatus('Spaltenname geändert', 'success');
  }

  function cancelHeaderRename() {
    editingHeaderCol = -1;
    editingHeaderValue = '';
  }

  function beginColumnResize(event, colIndex) {
    event.preventDefault();
    event.stopPropagation();
    resizingColumn = {
      colIndex,
      startX: event.clientX,
      startWidth: Math.max(columnWidths[colIndex] ?? 10, 6),
    };
  }

  function handleWindowMouseMove(event) {
    if (!resizingColumn) return;
    const deltaCh = Math.round((event.clientX - resizingColumn.startX) / 8);
    const nextWidth = Math.max(6, resizingColumn.startWidth + deltaCh);
    columnWidths = columnWidths.map((width, index) => (index === resizingColumn.colIndex ? nextWidth : width));
  }

  function handleWindowMouseUp() {
    selectionMouseActive = false;
    if (resizingColumn) {
      setStatus('Spaltenbreite angepasst', 'success');
    }
    resizingColumn = null;
  }

  function isTextInputTarget(target) {
    if (!(target instanceof HTMLElement)) return false;
    const tag = target.tagName;
    return tag === 'INPUT' || tag === 'TEXTAREA' || target.isContentEditable;
  }

  function clearSelectedCellValue() {
    if (guardReadOnly()) return false;
    const rowIndex = selectedCell.row;
    const colIndex = selectedCell.col;
    if (rowIndex < 0 || colIndex < 0) return false;

    const rowId = rowIdAt(rowIndex);
    if (!rowId || deletedRowIds.has(rowId)) return false;
    if (!rowLoaded(rowIndex)) return false;
    if (rowIndex >= csvData.length || colIndex >= headers.length) return false;
    const oldValue = csvData[rowIndex][colIndex] ?? '';
    if (oldValue === '') return false;

    const nextData = [...csvData];
    const nextRow = [...nextData[rowIndex]];
    nextRow[colIndex] = '';
    nextData[rowIndex] = nextRow;
    csvData = nextData;

    const key = cellKey(rowIndex, colIndex);
    const wasModified = modifiedCells.has(key);
    if (key) {
      const nextModified = new Set(modifiedCells);
      nextModified.add(key);
      modifiedCells = nextModified;
    }

    recordAction({ type: 'cell_edit', rowId, col: colIndex, oldValue, newValue: '', wasModified });
    setStatus('Zellinhalt gelöscht', 'info');
    return true;
  }

  function ensureSelection() {
    if (visibleRowCount === 0 || visibleColumnCount === 0) return false;

    const validRow = displayIndexForActualRow(selectedCell.row) >= 0;
    const isFullRow = selectedCell.col === -1;
    const validCol = isFullRow || (selectedCell.col >= 0 && selectedCell.col < headers.length);
    if (validRow && validCol) return true;

    const fallbackRow = validRow ? selectedCell.row : actualRowForDisplayIndex(0);
    setSingleCellSelection(fallbackRow, firstVisibleColumn());
    return true;
  }

  function focusCellInView(rowIndex, colIndex) {
    const displayIndex = displayIndexForActualRow(rowIndex);
    if (displayIndex < 0) return;

    if (tableContainer) {
      const rowTop = displayIndex * ROW_HEIGHT;
      const rowBottom = rowTop + ROW_HEIGHT;
      const viewTop = tableContainer.scrollTop;
      const headerHeight = 33;
      const viewBottom = viewTop + tableContainer.clientHeight;
      if (rowTop < viewTop + headerHeight)
        tableContainer.scrollTop = rowTop - headerHeight;
      else if (rowBottom > viewBottom)
        tableContainer.scrollTop = rowBottom - tableContainer.clientHeight;
    }
    void ensureRangeLoaded(rowIndex, rowIndex + 1);
    tick().then(() => {
      const tr = tableContainer?.querySelector(`tr[data-row-index="${rowIndex}"]`);
      if (!tr) return;
      const childIndex = colIndex >= 0 ? visibleColumnPosition(colIndex) + 2 : 1;
      const td = tr.querySelector(`td:nth-child(${childIndex})`);
      if (td instanceof HTMLElement) td.scrollIntoView({ block: 'nearest', inline: 'nearest' });
    });
  }

  function moveSelection(rowIndex, colIndex, options = {}) {
    if (!ensureSelection()) return false;

    const clampedRow = Math.max(0, Math.min(rowIndex, csvData.length - 1));
    const safeCol = colIndex === -1 ? -1 : nearestVisibleColumn(Math.max(0, Math.min(colIndex, headers.length - 1)));
    const clampedCol = safeCol;
    if (options.extend && selectionAnchor.row >= 0 && selectionAnchor.col >= 0 && clampedCol >= 0) {
      setSelectedRange(selectionAnchor.row, selectionAnchor.col, clampedRow, clampedCol);
    } else if (clampedCol === -1) {
      setRowSelection(clampedRow);
    } else {
      setSingleCellSelection(clampedRow, clampedCol);
    }
    focusCellInView(clampedRow, clampedCol);
    return true;
  }

  function moveSelectionByTab(delta) {
    if (!ensureSelection()) return false;
    const rows = visibleRowCount;
    const cols = visibleColumnCount;
    if (rows === 0 || cols === 0) return false;

    const startColPos = selectedCell.col === -1 ? 0 : Math.max(0, visibleColumnPosition(selectedCell.col));
    const maxLinear = rows * cols - 1;
    const currentLinear = displayIndexForActualRow(selectedCell.row) * cols + startColPos;
    const nextLinear = Math.max(0, Math.min(currentLinear + delta, maxLinear));
    const nextRow = actualRowForDisplayIndex(Math.floor(nextLinear / cols));
    const nextCol = visibleColumnIndices[nextLinear % cols];
    return moveSelection(nextRow, nextCol);
  }

  function moveSelectionByVisibleRow(delta, options = {}) {
    if (!ensureSelection()) return false;
    const currentDisplayIndex = displayIndexForActualRow(selectedCell.row);
    if (currentDisplayIndex < 0) return false;
    const targetDisplayIndex = Math.max(0, Math.min(currentDisplayIndex + delta, filteredRowIndices.length - 1));
    const targetRow = actualRowForDisplayIndex(targetDisplayIndex);
    if (targetRow < 0) return false;
    return moveSelection(targetRow, selectedCell.col, options);
  }

  function startEditingSelectedCell() {
    if (guardReadOnly()) return false;
    if (!ensureSelection()) return false;
    const rowIndex = selectedCell.row;
    const colIndex = selectedCell.col === -1 ? firstVisibleColumn() : selectedCell.col;
    const rowId = rowIdAt(rowIndex);
    if (!rowId || deletedRowIds.has(rowId)) return false;

    const value = csvData[rowIndex]?.[colIndex] ?? '';
    handleCellDoubleClick(rowIndex, colIndex, value);
    return true;
  }

  function selectedRowsForClipboard() {
    if (selectedCell.row < 0) return [];

    const range = selectedCell.col < 0 ? null : selectionRange;
    const cols = visibleColumnIndices.filter((col) => !range || (col >= range.startCol && col <= range.endCol));
    const first = range?.startRow ?? selectedCell.row;
    const last = range?.endRow ?? selectedCell.row;
    const rows = [];
    const firstDisplay = displayIndexForActualRow(first);
    const lastDisplay = displayIndexForActualRow(last);
    if (firstDisplay < 0 || lastDisplay < 0) return [];
    for (let i = firstDisplay; i <= lastDisplay; i++) {
      const row = filteredRowIndices[i];
      rows.push(cols.map((col) => csvData[row]?.[col] ?? ''));
    }
    return rows;
  }

  async function handleCopySelection() {
    try {
      if (!ensureSelection()) return;

      if (selectedCell.col >= 0 && selectionRange) {
        await ensureRangeLoaded(selectionRange.startRow, selectionRange.endRow + 1);
      } else if (selectedCell.row >= 0) {
        await ensureRangeLoaded(selectedCell.row, selectedCell.row + 1);
      }

      const rows = selectedRowsForClipboard();
      if (rows.length === 0) return;

      await ClipboardSetText(formatClipboardTable(rows));
      setStatus('Auswahl in die Zwischenablage kopiert', 'success');
    } catch (error) {
      await reportClientError('clipboard.copy', error);
      setStatus(`Kopieren fehlgeschlagen: ${String(error)}`, 'error');
    }
  }

  async function handlePasteSelection() {
    try {
      if (guardReadOnly()) return;
      if (!ensureSelection()) return;

      const clipboardText = await ClipboardGetText();
      const pastedRows = parseClipboardTable(clipboardText);
      if (pastedRows.length === 0) return;

      if (!await ensureAllRowsLoaded('Lade alle Zeilen für Einfügen …')) return;

      const startRow = Math.max(selectedCell.row, 0);
      const startCol = selectedCell.col === -1 ? firstVisibleColumn() : selectedCell.col;
      const plan = createPastePlan({
        csvData,
        rowIds,
        newRowIds,
        deletedRowIds,
        modifiedCells,
        headers,
        startRow,
        startCol,
        pastedRows,
        visibleRows: filteredRowIndices,
        visibleColumns: visibleColumnIndices,
        createRowId,
      });
      if (!plan) {
        setStatus('Einfügen hat keine Änderungen verursacht', 'info');
        return;
      }

      csvData = plan.csvData;
      rowIds = plan.rowIds;
      newRowIds = plan.newRowIds;
      deletedRowIds = plan.deletedRowIds;
      modifiedCells = plan.modifiedCells;
      recordAction({ type: 'batch', actions: plan.actions });
      setSelectedRange(startRow, startCol, plan.endRow, plan.endCol);
      focusCellInView(plan.endRow, plan.endCol);
      setStatus(`${plan.changedCells} Zellen eingefügt`, 'success');
    } catch (error) {
      await reportClientError('clipboard.paste', error);
      setStatus(`Einfügen fehlgeschlagen: ${String(error)}`, 'error');
    }
  }

  function handleGlobalKeyDown(event) {
    if (fileBusy || progressState.active || importDialog.visible || conflictDialog.visible || preferencesDialogVisible || filterEditor.visible || gotoRowVisible) return;
    if (isTextInputTarget(event.target) && !((event.metaKey || event.ctrlKey) && event.key.toLowerCase() === 's')) return;

    const cmdOrCtrl = event.metaKey || event.ctrlKey;
    const plain = !event.metaKey && !event.ctrlKey && !event.altKey;
    const key = event.key;

    if (cmdOrCtrl && !event.altKey && !event.shiftKey && key.toLowerCase() === 's') {
      event.preventDefault();
      void handleSave();
      return;
    }

    if (cmdOrCtrl && !event.altKey && event.shiftKey && key.toLowerCase() === 's') {
      event.preventDefault();
      void handleSaveAs();
      return;
    }

    if (cmdOrCtrl && !event.altKey && !event.shiftKey && key.toLowerCase() === 'o') {
      event.preventDefault();
      void handleOpenFileDialog();
      return;
    }

    if (cmdOrCtrl && !event.altKey && !event.shiftKey && key.toLowerCase() === 'r') {
      event.preventDefault();
      void handleRefresh();
      return;
    }

    if (cmdOrCtrl && !event.altKey && !event.shiftKey && key.toLowerCase() === 'c') {
      event.preventDefault();
      void handleCopySelection();
      return;
    }

    if (cmdOrCtrl && !event.altKey && !event.shiftKey && key.toLowerCase() === 'v') {
      event.preventDefault();
      void handlePasteSelection();
      return;
    }

    if (cmdOrCtrl && !event.altKey && key.toLowerCase() === 'z') {
      event.preventDefault();
      if (event.shiftKey) {
        redo();
      } else {
        undo();
      }
      return;
    }

    if (cmdOrCtrl && !event.altKey && !event.shiftKey && key.toLowerCase() === 'g') {
      event.preventDefault();
      openGotoRow();
      return;
    }

    if (cmdOrCtrl && !event.altKey && !event.shiftKey && key.toLowerCase() === 'f') {
      event.preventDefault();
      void toggleSearch(false);
      return;
    }

    if (cmdOrCtrl && !event.altKey && key.toLowerCase() === 'h') {
      event.preventDefault();
      void toggleSearch(true);
      return;
    }

    if (editingCell.row >= 0 && editingCell.col >= 0) return;

    if (!cmdOrCtrl && !event.altKey && event.shiftKey && key.startsWith('Arrow')) {
      if (!ensureSelection()) return;
      const baseCol = selectedCell.col === -1 ? firstVisibleColumn() : selectedCell.col;
      if (key === 'ArrowUp') {
        if (moveSelectionByVisibleRow(-1, { extend: true })) event.preventDefault();
      } else if (key === 'ArrowDown') {
        if (moveSelectionByVisibleRow(1, { extend: true })) event.preventDefault();
      } else if (key === 'ArrowLeft') {
        if (moveSelection(selectedCell.row, nextVisibleColumn(baseCol, -1), { extend: true })) event.preventDefault();
      } else if (key === 'ArrowRight') {
        if (moveSelection(selectedCell.row, nextVisibleColumn(baseCol, 1), { extend: true })) event.preventDefault();
      }
      return;
    }

    if (key === 'Delete' || key === 'Backspace') {
      if (selectedCell.col === -1 && canRemoveRow) {
        event.preventDefault();
        void handleRemoveRow();
        return;
      }

      if ((cmdOrCtrl || event.shiftKey) && canRemoveRow) {
        event.preventDefault();
        void handleRemoveRow();
        return;
      }

      if (key === 'Delete' && plain && !event.shiftKey && clearSelectedCellValue()) {
        event.preventDefault();
      }
      return;
    }

    if (key === 'F2' && plain) {
      if (startEditingSelectedCell()) event.preventDefault();
      return;
    }

    if (key === 'Enter' && plain) {
      if (startEditingSelectedCell()) event.preventDefault();
      return;
    }

    if (key === 'Tab' && !event.metaKey && !event.ctrlKey && !event.altKey) {
      if (moveSelectionByTab(event.shiftKey ? -1 : 1)) {
        event.preventDefault();
      }
      return;
    }

    if ((key === 'Home' || key === 'End') && cmdOrCtrl && !event.altKey) {
      if (!ensureSelection()) return;
      if (key === 'Home') {
        const targetRow = actualRowForDisplayIndex(0);
        if (targetRow >= 0 && moveSelection(targetRow, firstVisibleColumn())) event.preventDefault();
      } else {
        const targetRow = actualRowForDisplayIndex(filteredRowIndices.length - 1);
        if (targetRow >= 0 && moveSelection(targetRow, lastVisibleColumn())) event.preventDefault();
      }
      return;
    }

    if (
      cmdOrCtrl &&
      !event.altKey &&
      (key === 'ArrowUp' || key === 'ArrowDown' || key === 'ArrowLeft' || key === 'ArrowRight')
    ) {
      if (!ensureSelection()) return;
      if (key === 'ArrowUp') {
        if (moveSelection(actualRowForDisplayIndex(0), selectedCell.col)) event.preventDefault();
      } else if (key === 'ArrowDown') {
        if (moveSelection(actualRowForDisplayIndex(visibleRowCount - 1), selectedCell.col)) event.preventDefault();
      } else if (key === 'ArrowLeft') {
        if (moveSelection(selectedCell.row, firstVisibleColumn())) event.preventDefault();
      } else if (key === 'ArrowRight') {
        if (moveSelection(selectedCell.row, lastVisibleColumn())) event.preventDefault();
      }
      return;
    }

    if (!plain) return;
    if (!ensureSelection()) return;

    if (key === 'ArrowUp') {
      if (moveSelectionByVisibleRow(-1)) event.preventDefault();
      return;
    }
    if (key === 'ArrowDown') {
      if (moveSelectionByVisibleRow(1)) event.preventDefault();
      return;
    }
    if (key === 'ArrowLeft') {
      if (selectedCell.col === -1) {
        if (moveSelection(selectedCell.row, lastVisibleColumn())) event.preventDefault();
      } else {
        if (moveSelection(selectedCell.row, nextVisibleColumn(selectedCell.col, -1))) event.preventDefault();
      }
      return;
    }
    if (key === 'ArrowRight') {
      if (selectedCell.col === -1) {
        if (moveSelection(selectedCell.row, firstVisibleColumn())) event.preventDefault();
      } else {
        if (moveSelection(selectedCell.row, nextVisibleColumn(selectedCell.col, 1))) event.preventDefault();
      }
      return;
    }

    if (key === 'Home') {
      if (moveSelection(selectedCell.row, firstVisibleColumn())) event.preventDefault();
      return;
    }
    if (key === 'End') {
      if (moveSelection(selectedCell.row, lastVisibleColumn())) event.preventDefault();
    }
  }

  function commitCellEdit(rowIndex, colIndex) {
    if (editingCell.row !== rowIndex || editingCell.col !== colIndex || !rowLoaded(rowIndex)) return;
    const ck = cellKey(rowIndex, colIndex);
    const newValue = editingValue;
    const wasModified = modifiedCells.has(ck);
    if (newValue !== originalValue) {
      csvData[rowIndex][colIndex] = newValue;
      if (ck) {
        const nextModified = new Set(modifiedCells);
        nextModified.add(ck);
        modifiedCells = nextModified;
      }
      const rowId = rowIdAt(rowIndex);
      if (rowId) {
        recordAction({ type: 'cell_edit', rowId, col: colIndex, oldValue: originalValue, newValue, wasModified });
      }
    }
  }

  function handleKeyDown(event, rowIndex, colIndex) {
    if (event.isComposing) return;
    if (event.key === 'Escape') {
      editingCell = { row: -1, col: -1 };
    } else if (event.key === 'Enter') {
      commitCellEdit(rowIndex, colIndex);
      editingCell = { row: -1, col: -1 };
    }
  }

  function handleBlur(rowIndex, colIndex) {
    if (editingCell.row !== rowIndex || editingCell.col !== colIndex) return;
    commitCellEdit(rowIndex, colIndex);
    editingCell = { row: -1, col: -1 };
  }

  function finishEditing() {
    if (editingCell.row >= 0) handleBlur(editingCell.row, editingCell.col);
    if (editingHeaderCol >= 0) commitHeaderRename(editingHeaderCol);
  }

  function handleSave() {
    return saveDocument('save');
  }

  function handleSaveAs() {
    return saveDocument('copy');
  }

  async function saveDocument(mode) {
    if (fileBusy || progressState.active || !headers.length || importDialog.visible || conflictDialog.visible || preferencesDialogVisible) return;
    if (mode !== 'copy' && guardReadOnly()) return;
    finishEditing();
    fileBusy = true;
    try {
      if (mode === 'save' && await maybeOpenConflictDialog('save')) return;
      if (!await ensureAllRowsLoaded('Lade alle Zeilen zum Speichern …')) return;
      const payload = buildSavePayload();
      if (mode === 'copy') {
        if (!await SaveCSVDataAs(payload)) return;
      } else if (mode === 'overwrite') {
        await ForceSaveCSVData(payload);
      } else {
        await SaveCSVData(payload);
      }
      await reloadLoadedFile(mode === 'overwrite' ? 'Datei trotz Konflikt überschrieben' : 'Datei erfolgreich gespeichert');
      saveFlash = true;
      setTimeout(() => { saveFlash = false; }, 700);
    } catch (error) {
      if (String(error).includes('file changed on disk') && await maybeOpenConflictDialog('save')) return;
      await reportClientError('file.save', error);
      setStatus(`Speichern fehlgeschlagen: ${String(error)}`, 'error');
    } finally {
      fileBusy = false;
    }
  }

  async function handleOpenFileDialog() {
    if (fileBusy || progressState.active) return;
    finishEditing();
    fileBusy = true;
    let selectedPath;
    try {
      selectedPath = await SelectOpenFile();
    } catch (error) {
      setStatus(`Öffnen fehlgeschlagen: ${String(error)}`, 'error');
    } finally {
      fileBusy = false;
    }
    if (selectedPath) await openPath(selectedPath);
  }

  async function openPath(filePath) {
    if (!filePath || fileBusy || progressState.active) return;
    finishEditing();
    if (isPreviewableImportPath(filePath)) {
      await openImportDialog(filePath);
      return;
    }
    fileBusy = true;
    try {
      await tick();
      await unsavedSync;
      if (await OpenRecentFile(filePath)) await reloadLoadedFile();
    } catch (error) {
      await reportClientError('file.open', error);
      await refreshFileContext();
      setStatus(`Öffnen fehlgeschlagen: ${String(error)}`, 'error');
    } finally {
      fileBusy = false;
    }
  }

  async function handleSheetSwitch(sheetName) {
    if (!sheetInfo.enabled || sheetName === sheetInfo.current || fileBusy || progressState.active) return;
    finishEditing();
    fileBusy = true;
    try {
      if (hasUnsavedChanges) {
        const discardChanges = await ConfirmDiscardChanges();
        if (!discardChanges) return;
      }
      await LoadSheet(sheetName);
      await reloadLoadedFile(`Sheet ${sheetName} geladen`, 'success');
    } catch (error) {
      await reportClientError('sheet.load', error);
      setStatus(`Sheet konnte nicht geladen werden: ${String(error)}`, 'error');
    } finally {
      fileBusy = false;
    }
  }

  async function handleAddRowAbove() {
    if (guardReadOnly()) return;
    if (!canAddRow) return;
    if (!await ensureAllRowsLoaded('Lade alle Zeilen für Zeilenänderungen …')) return;
    insertRowAt(selectedCell.row);
  }

  async function handleAddRowBelow() {
    if (guardReadOnly()) return;
    if (!canAddRow) return;
    if (!await ensureAllRowsLoaded('Lade alle Zeilen für Zeilenänderungen …')) return;
    insertRowAt(selectedCell.row + 1);
  }

  async function handleAppendRow() {
    if (guardReadOnly()) return;
    if (!await ensureAllRowsLoaded('Lade alle Zeilen für Zeilenänderungen …')) return;
    insertRowAt(csvData.length);
  }

  async function handleRemoveRow() {
    if (guardReadOnly()) return;
    if (!await ensureAllRowsLoaded('Lade alle Zeilen für Zeilenänderungen …')) return;
    if (!canRemoveRow) return;
    const currentRow = selectedCell.row;
    const currentCol = selectedCell.col;
    const currentRowId = rowIdAt(currentRow);
    if (!currentRowId) return;
    const removeUnsavedRow = newRowIds.has(currentRowId);

    if (removeUnsavedRow) {
      const rowData = [...csvData[currentRow]];
      csvData = [...csvData.slice(0, currentRow), ...csvData.slice(currentRow + 1)];
      rowIds = [...rowIds.slice(0, currentRow), ...rowIds.slice(currentRow + 1)];
      const nextNewRowIds = new Set(newRowIds);
      nextNewRowIds.delete(currentRowId);
      newRowIds = nextNewRowIds;
      clearModifiedForRow(currentRowId);
      modifiedCells = new Set(modifiedCells);

      recordAction({ type: 'row_remove', rowId: currentRowId, index: currentRow, data: rowData });
    } else {
      const wasDeleted = deletedRowIds.has(currentRowId);
      if (wasDeleted) {
        const nextDeletedRowIds = new Set(deletedRowIds);
        nextDeletedRowIds.delete(currentRowId);
        deletedRowIds = nextDeletedRowIds;
        selectedCell = { row: currentRow, col: currentCol };
        recordAction({ type: 'row_restore', rowId: currentRowId });
      } else {
        const nextDeletedRowIds = new Set(deletedRowIds);
        nextDeletedRowIds.add(currentRowId);
        deletedRowIds = nextDeletedRowIds;
        recordAction({ type: 'row_delete', rowId: currentRowId, index: currentRow, data: [...csvData[currentRow]] });

        const preferredRow = currentRow + 1;
        const nextActiveRow = findNextActiveRow(preferredRow);
        if (nextActiveRow >= 0) {
          selectedCell = { row: nextActiveRow, col: currentCol };
        } else {
          selectedCell = { row: currentRow, col: currentCol };
        }
      }
    }
  }

  async function handleRefresh() {
    if (fileBusy || progressState.active || !currentFile.loaded) return;
    finishEditing();
    fileBusy = true;
    try {
      if (hasUnsavedChanges && await maybeOpenConflictDialog('reload')) return;
      if (hasUnsavedChanges) {
        const discardChanges = await ConfirmDiscardChanges();
        if (!discardChanges) return;
      }
      await ReloadCSV();
      await reloadLoadedFile('Daten neu geladen', 'info');
    } catch (error) {
      await reportClientError('file.reload', error);
      setStatus(`Neuladen fehlgeschlagen: ${String(error)}`, 'error');
    } finally {
      fileBusy = false;
    }
  }

  function applyInverse(action, isRedo = false) {
    const t = action.type;

    if (t === 'cell_edit') {
      const idx = rowIndexById(action.rowId);
      if (idx < 0) return null;
      const value = isRedo ? action.newValue : action.oldValue;
      const nextData = [...csvData];
      const nextRow = [...nextData[idx]];
      nextRow[action.col] = value;
      nextData[idx] = nextRow;
      csvData = nextData;

      const key = `${action.rowId},${action.col}`;
      const nextModified = new Set(modifiedCells);
      if (isRedo || action.wasModified) {
        nextModified.add(key);
      } else {
        nextModified.delete(key);
      }
      modifiedCells = nextModified;

      selectedCell = { row: idx, col: action.col };
      return action;
    }

    if (t === 'row_insert') {
      if (isRedo) {
        // Redo insert = re-insert the row
        const insertIdx = Math.min(action.index, csvData.length);
        const nextData = [...csvData];
        const nextIds = [...rowIds];
        nextData.splice(insertIdx, 0, [...action.data]);
        nextIds.splice(insertIdx, 0, action.rowId);
        csvData = nextData;
        rowIds = nextIds;

        const nextNew = new Set(newRowIds);
        nextNew.add(action.rowId);
        newRowIds = nextNew;
        selectedCell = { row: insertIdx, col: 0 };
      } else {
        // Undo insert = remove the row
        const idx = rowIndexById(action.rowId);
        if (idx < 0) return null;
        csvData = [...csvData.slice(0, idx), ...csvData.slice(idx + 1)];
        rowIds = [...rowIds.slice(0, idx), ...rowIds.slice(idx + 1)];

        const nextNew = new Set(newRowIds);
        nextNew.delete(action.rowId);
        newRowIds = nextNew;
        clearModifiedForRow(action.rowId);
        modifiedCells = new Set(modifiedCells);
        if (selectedCell.row >= csvData.length) {
          selectedCell = { row: Math.max(0, csvData.length - 1), col: 0 };
        }
      }
      return action;
    }

    if (t === 'row_delete') {
      if (isRedo) {
        const nextDeleted = new Set(deletedRowIds);
        nextDeleted.add(action.rowId);
        deletedRowIds = nextDeleted;
      } else {
        const nextDeleted = new Set(deletedRowIds);
        nextDeleted.delete(action.rowId);
        deletedRowIds = nextDeleted;
        const idx = rowIndexById(action.rowId);
        if (idx >= 0) selectedCell = { row: idx, col: 0 };
      }
      return action;
    }

    if (t === 'row_restore') {
      if (isRedo) {
        // Redo restore = un-delete again
        const nextDeleted = new Set(deletedRowIds);
        nextDeleted.delete(action.rowId);
        deletedRowIds = nextDeleted;
        const idx = rowIndexById(action.rowId);
        if (idx >= 0) selectedCell = { row: idx, col: 0 };
      } else {
        // Undo restore = re-delete
        const nextDeleted = new Set(deletedRowIds);
        nextDeleted.add(action.rowId);
        deletedRowIds = nextDeleted;
      }
      return action;
    }

    if (t === 'row_remove') {
      if (isRedo) {
        // Redo remove = remove again
        const idx = rowIndexById(action.rowId);
        if (idx < 0) return null;
        csvData = [...csvData.slice(0, idx), ...csvData.slice(idx + 1)];
        rowIds = [...rowIds.slice(0, idx), ...rowIds.slice(idx + 1)];

        const nextNew = new Set(newRowIds);
        nextNew.delete(action.rowId);
        newRowIds = nextNew;
        clearModifiedForRow(action.rowId);
        modifiedCells = new Set(modifiedCells);
      } else {
        // Undo remove = re-insert
        const insertIdx = Math.min(action.index, csvData.length);
        const nextData = [...csvData];
        const nextIds = [...rowIds];
        nextData.splice(insertIdx, 0, [...action.data]);
        nextIds.splice(insertIdx, 0, action.rowId);
        csvData = nextData;
        rowIds = nextIds;

        const nextNew = new Set(newRowIds);
        nextNew.add(action.rowId);
        newRowIds = nextNew;
        selectedCell = { row: insertIdx, col: 0 };
      }
      return action;
    }

    if (t === 'column_insert' || t === 'column_delete') {
      changeColumn(action, (t === 'column_insert') === isRedo);
      return action;
    }

    if (t === 'column_rename') {
      const nextHeader = isRedo ? action.newHeader : action.oldHeader;
      headers = [...headers.slice(0, action.colIndex), nextHeader, ...headers.slice(action.colIndex + 1)];
      return action;
    }

    if (t === 'sort') {
      const targetOrder = isRedo ? action.newOrder : action.previousOrder;
      const orderMap = new Map();
      rowIds.forEach((id, i) => orderMap.set(id, i));

      const newCsvData = targetOrder.map(id => csvData[orderMap.get(id)]);
      csvData = newCsvData;
      rowIds = [...targetOrder];

      // Update selection to follow rowId
      if (selectedRowId) {
        const newIdx = rowIds.indexOf(selectedRowId);
        if (newIdx >= 0) selectedCell = { row: newIdx, col: selectedCell.col };
      }

      return action;
    }

    if (t === 'batch') {
      const actions = isRedo ? action.actions : [...action.actions].reverse();
      for (const sub of actions) {
        applyInverse(sub, isRedo);
      }
      return action;
    }

    return null;
  }

  function undo() {
    if (fileBusy || progressState.active) return;
    const action = history.popUndo();
    if (!action) return;
    const reverse = applyInverse(action, false);
    if (reverse) history.pushRedo(reverse);
    refreshUndoCount();
  }

  function redo() {
    if (fileBusy || progressState.active) return;
    const action = history.popRedo();
    if (!action) return;
    const reverse = applyInverse(action, true);
    if (reverse) history.pushUndo(reverse);
    refreshUndoCount();
  }

  function shiftModifiedCellsForInsert(colIndex) {
    const nextModified = new Set();
    for (const key of modifiedCells) {
      const [rid, colStr] = key.split(',');
      const col = parseInt(colStr, 10);
      if (col >= colIndex) {
        nextModified.add(`${rid},${col + 1}`);
      } else {
        nextModified.add(key);
      }
    }
    modifiedCells = nextModified;
  }

  function shiftModifiedCellsForDelete(colIndex) {
    const nextModified = new Set();
    for (const key of modifiedCells) {
      const [rid, colStr] = key.split(',');
      const col = parseInt(colStr, 10);
      if (col === colIndex) continue;
      if (col > colIndex) {
        nextModified.add(`${rid},${col - 1}`);
      } else {
        nextModified.add(key);
      }
    }
    modifiedCells = nextModified;
  }

  function shiftHiddenColumnsForInsert(colIndex) {
    const nextHidden = new Set();
    for (const hiddenIndex of hiddenColumns) {
      nextHidden.add(hiddenIndex >= colIndex ? hiddenIndex + 1 : hiddenIndex);
    }
    hiddenColumns = nextHidden;
  }

  function shiftHiddenColumnsForDelete(colIndex) {
    const nextHidden = new Set();
    for (const hiddenIndex of hiddenColumns) {
      if (hiddenIndex === colIndex) continue;
      nextHidden.add(hiddenIndex > colIndex ? hiddenIndex - 1 : hiddenIndex);
    }
    hiddenColumns = nextHidden;
  }

  function hideColumn(colIndex) {
    if (visibleColumnCount <= 1) return;
    hiddenColumns = new Set([...hiddenColumns, colIndex]);
    const fallbackCol = nearestVisibleColumn(colIndex);
    if (selectedCell.col === colIndex && fallbackCol >= 0) {
      setSingleCellSelection(selectedCell.row, fallbackCol);
    }
    frozenColumnCount = Math.min(frozenColumnCount, visibleColumnCount - 1);
    closeCtxMenu();
    setStatus('Spalte ausgeblendet', 'info');
  }

  function showHiddenColumn(colIndex) {
    const nextHidden = new Set(hiddenColumns);
    nextHidden.delete(colIndex);
    hiddenColumns = nextHidden;
    setStatus('Spalte eingeblendet', 'success');
  }

  function showAllHiddenColumns() {
    hiddenColumns = new Set();
    setStatus('Alle Spalten eingeblendet', 'success');
  }

  function freezeColumnsThrough(colIndex) {
    const visiblePos = visibleColumnPosition(colIndex);
    if (visiblePos < 0) return;
    frozenColumnCount = visiblePos + 1;
    closeCtxMenu();
    setStatus('Spaltenfixierung gesetzt', 'success');
  }

  function clearFrozenColumns() {
    frozenColumnCount = 0;
    closeCtxMenu();
    setStatus('Spaltenfixierung gelöst', 'info');
  }

  function closeFilterEditor() {
    filterEditor = { ...filterEditor, visible: false };
  }

  function ensureSelectionVisibleAfterFilter() {
    if (selectedCell.row >= 0 && displayIndexForActualRow(selectedCell.row) >= 0) {
      return;
    }

    const firstVisibleRow = actualRowForDisplayIndex(0);
    if (firstVisibleRow >= 0) {
      setSingleCellSelection(firstVisibleRow, Math.max(0, selectedCell.col));
      focusCellInView(firstVisibleRow, Math.max(0, selectedCell.col));
      return;
    }

    selectionManagedUpdate = true;
    selectionAnchor = { row: -1, col: -1 };
    selectionFocus = { row: -1, col: -1 };
    selectedCell = { row: -1, col: -1 };
  }

  async function openFilterEditor(colIndex, x = 0, y = 0) {
    if (!await ensureAllRowsLoaded('Lade alle Zeilen für Filter …')) return;
    const current = columnFilters[colIndex] ?? { mode: 'contains', value: '' };
    filterEditor = {
      visible: true,
      x,
      y,
      colIndex,
      mode: current.mode,
      value: current.value ?? '',
    };
  }

  function applyCurrentFilter() {
    if (filterEditor.colIndex < 0) return;

    const nextFilters = { ...columnFilters };
    const trimmedValue = String(filterEditor.value ?? '').trim();
    const needsValue = !['empty', 'not-empty'].includes(filterEditor.mode);

    if (needsValue && trimmedValue === '') {
      delete nextFilters[filterEditor.colIndex];
    } else {
      nextFilters[filterEditor.colIndex] = {
        mode: filterEditor.mode,
        value: needsValue ? filterEditor.value : '',
      };
    }

    columnFilters = nextFilters;
    closeFilterEditor();
    if (tableContainer) tableContainer.scrollTop = 0;
    void tick().then(ensureSelectionVisibleAfterFilter);
    setStatus('Filter aktualisiert', 'success');
  }

  function clearColumnFilter(colIndex = filterEditor.colIndex) {
    if (colIndex < 0) return;
    const nextFilters = { ...columnFilters };
    delete nextFilters[colIndex];
    columnFilters = nextFilters;
    closeFilterEditor();
    if (tableContainer) tableContainer.scrollTop = 0;
    void tick().then(ensureSelectionVisibleAfterFilter);
    setStatus('Filter entfernt', 'info');
  }

  // ── Context Menu State ──
  let ctxMenu = { visible: false, x: 0, y: 0, items: [], target: null };

  function closeCtxMenu() {
    ctxMenu = { ...ctxMenu, visible: false };
  }

  function openRowContextMenu(event, rowIndex) {
    event.preventDefault();
    selectedCell = { row: rowIndex, col: selectedCell.col >= 0 ? selectedCell.col : 0 };
    const rid = rowIdAt(rowIndex);
    const isDeleted = rid && deletedRowIds.has(rid);
    const items = [
      { id: 'insert-above', label: 'Zeile oberhalb einfügen', disabled: isDeleted },
      { id: 'insert-below', label: 'Zeile unterhalb einfügen', disabled: isDeleted },
      { separator: true },
      isDeleted
        ? { id: 'restore-row', label: 'Zeile wiederherstellen' }
        : { id: 'delete-row', label: 'Zeile löschen', shortcut: '⌘⌫' },
      { separator: true },
      { id: 'goto-row', label: 'Gehe zu Zeile …', shortcut: '⌘G' },
    ];
    ctxMenu = { visible: true, x: event.clientX, y: event.clientY, items, target: { type: 'row', rowIndex } };
  }

  function openHeaderContextMenu(event, colIndex) {
    event.preventDefault();
    const items = [
      { id: 'rename-col', label: 'Spalte umbenennen', disabled: currentFile.generatedHeaders || currentFile.readOnly },
      { separator: true },
      { id: 'sort-asc', label: 'Aufsteigend sortieren' },
      { id: 'sort-desc', label: 'Absteigend sortieren' },
      { separator: true },
      { id: 'freeze-through-col', label: 'Bis hier fixieren' },
      { id: 'clear-freeze', label: 'Fixierung lösen', disabled: frozenColumnCount === 0 },
      { id: 'hide-col', label: 'Spalte ausblenden', disabled: visibleColumnCount <= 1 },
      { separator: true },
      { id: 'filter-col', label: 'Filter …' },
      { id: 'clear-filter-col', label: 'Filter entfernen', disabled: !columnFilters[colIndex] },
      { separator: true },
      { id: 'insert-col-left', label: 'Spalte links einfügen' },
      { id: 'insert-col-right', label: 'Spalte rechts einfügen' },
      { separator: true },
      { id: 'delete-col', label: 'Spalte löschen', disabled: headers.length <= 1 },
    ];
    ctxMenu = { visible: true, x: event.clientX, y: event.clientY, items, target: { type: 'col', colIndex } };
  }

  function handleCtxSelect(event) {
    const item = event.detail;
    const target = ctxMenu.target;
    closeCtxMenu();

    if (target?.type === 'row') {
      const ri = target.rowIndex;
      if (item.id === 'insert-above') void handleAddRowAbove();
      else if (item.id === 'insert-below') void handleAddRowBelow();
      else if (item.id === 'delete-row') void handleRemoveRow();
      else if (item.id === 'restore-row') void handleRemoveRow();
      else if (item.id === 'goto-row') openGotoRow();
    } else if (target?.type === 'col') {
      const ci = target.colIndex;
      if (item.id === 'rename-col') startHeaderRename(ci);
      else if (item.id === 'sort-asc') void sortByColumn(ci, 'asc');
      else if (item.id === 'sort-desc') void sortByColumn(ci, 'desc');
      else if (item.id === 'freeze-through-col') freezeColumnsThrough(ci);
      else if (item.id === 'clear-freeze') clearFrozenColumns();
      else if (item.id === 'hide-col') hideColumn(ci);
      else if (item.id === 'filter-col') void openFilterEditor(ci, ctxMenu.x, ctxMenu.y);
      else if (item.id === 'clear-filter-col') clearColumnFilter(ci);
      else if (item.id === 'insert-col-left') void insertColumnAt(ci);
      else if (item.id === 'insert-col-right') void insertColumnAt(ci + 1);
      else if (item.id === 'delete-col') void deleteColumnAt(ci);
    }
  }

  // ── Column Operations (Phase 3) ──
  function changeColumn(action, insert) {
    const { colIndex: col, header, cells, origin, width } = action;
    const splice = (list, value) => {
      const copy = [...list];
      if (insert) copy.splice(col, 0, value);
      else copy.splice(col, 1);
      return copy;
    };
    headers = splice(headers, header);
    columnOrigins = splice(columnOrigins, origin);
    columnWidths = splice(columnWidths, width);
    csvData = csvData.map((row, i) => {
      if (row.length < col || (cells && cells[i] === undefined)) return row;
      return splice(row, cells?.[i] ?? '');
    });
    const filters = {};
    for (const [index, filter] of Object.entries(columnFilters)) {
      const n = Number(index);
      if (insert || n !== col) filters[n < col ? n : n + (insert ? 1 : -1)] = filter;
    }
    columnFilters = filters;
    if (insert) {
      shiftModifiedCellsForInsert(col);
      shiftHiddenColumnsForInsert(col);
      if (action.modified) modifiedCells = new Set([...modifiedCells, ...action.modified]);
    } else {
      shiftModifiedCellsForDelete(col);
      shiftHiddenColumnsForDelete(col);
      if (hiddenColumns.size >= headers.length) hiddenColumns = new Set();
      frozenColumnCount = Math.min(frozenColumnCount, headers.length - hiddenColumns.size);
    }
    if (selectedCell.col >= headers.length) setSingleCellSelection(selectedCell.row, headers.length - 1);
  }

  async function insertColumnAt(colIndex) {
    if (guardReadOnly()) return;
    if (!await ensureAllRowsLoaded('Lade alle Zeilen für Spaltenänderungen …')) return;
    const ci = Math.max(0, Math.min(colIndex, headers.length));
    let suffix = ci + 1;
    while (headers.includes(`Spalte${suffix}`)) suffix++;
    const action = { type: 'column_insert', colIndex: ci, header: `Spalte${suffix}`, origin: -1, width: 8 };
    changeColumn(action, true);
    recordAction(action);
  }

  async function deleteColumnAt(colIndex) {
    if (guardReadOnly()) return;
    if (!await ensureAllRowsLoaded('Lade alle Zeilen für Spaltenänderungen …')) return;
    if (headers.length <= 1 || colIndex < 0 || colIndex >= headers.length) return;
    const action = {
      type: 'column_delete', colIndex, header: headers[colIndex],
      width: columnWidths[colIndex], origin: columnOrigins[colIndex],
      cells: csvData.map((row) => row[colIndex]),
      modified: [...modifiedCells].filter((key) => key.endsWith(`,${colIndex}`)),
    };
    changeColumn(action, false);
    recordAction(action);
  }

  // ── Sorting (Phase 4) ──
  function sortByColumn(colIndex, direction) {
    if (csvData.length === 0) return;
    return sortLoadedColumn(colIndex, direction);
  }

  async function sortLoadedColumn(colIndex, direction) {
    if (guardReadOnly()) return;
    if (csvData.length === 0) return;
    if (!await ensureAllRowsLoaded('Lade alle Zeilen zum Sortieren …')) return;
    const previousOrder = [...rowIds];

    const indices = csvData.map((_, i) => i);
    indices.sort((a, b) => {
      const va = csvData[a][colIndex] ?? '';
      const vb = csvData[b][colIndex] ?? '';
      const na = va.trim() ? Number(va) : NaN;
      const nb = vb.trim() ? Number(vb) : NaN;
      let cmp;
      if (!isNaN(na) && !isNaN(nb)) {
        cmp = na - nb;
      } else {
        cmp = va.localeCompare(vb, 'de');
      }
      return direction === 'desc' ? -cmp : cmp;
    });

    const newCsvData = indices.map(i => csvData[i]);
    const newRowIds = indices.map(i => rowIds[i]);
    if (newRowIds.every((id, idx) => id === previousOrder[idx])) return;
    const newOrder = [...newRowIds];
    csvData = newCsvData;
    rowIds = newRowIds;

    if (selectedRowId) {
      const newIdx = rowIds.indexOf(selectedRowId);
      if (newIdx >= 0) selectedCell = { row: newIdx, col: selectedCell.col };
    }

    recordAction({ type: 'sort', previousOrder, newOrder });
    setStatus(`Sortierung (${direction === 'desc' ? 'absteigend' : 'aufsteigend'}) abgeschlossen`, 'success');
  }

  // ── GoTo Row (Phase 7) ──
  let gotoRowVisible = false;
  let gotoRowValue = '';

  // ── Search State ──
  let searchVisible = false;
  let searchShowReplace = false;
  let searchMatches = [];
  let searchCurrentIndex = -1;
  let searchMatchSet = new Set();
  $: {
    const s = new Set();
    for (const m of searchMatches) s.add(`${m.row},${m.col}`);
    searchMatchSet = s;
  }

  async function toggleSearch(withReplace = false) {
    if (searchVisible && !withReplace) {
      handleSearchClose();
      return;
    }
    if (!await ensureAllRowsLoaded('Lade alle Zeilen für Suche/Ersetzen …')) return;
    searchVisible = true;
    searchShowReplace = withReplace;
    setStatus('Suche ist bereit', 'success');
  }

  function handleSearchMatchesChanged(event) {
    searchMatches = event.detail.matches;
    searchCurrentIndex = event.detail.currentMatchIndex;
  }

  function handleSearchNavigate(event) {
    const { row, col } = event.detail;
    moveSelection(row, col);
  }

  function handleSearchReplace(event) {
    replaceCells([event.detail]);
  }

  function handleSearchReplaceAll(event) {
    replaceCells(event.detail);
  }

  function replaceCells(replacements) {
    if (guardReadOnly() || fileBusy) return;
    const actions = [];
    const nextData = [...csvData];
    const nextModified = new Set(modifiedCells);
    for (const { row, col, oldValue, newValue } of replacements) {
      const rowId = rowIdAt(row);
      if (!rowId || deletedRowIds.has(rowId) || oldValue === newValue) continue;
      const key = `${rowId},${col}`;
      actions.push({ type: 'cell_edit', rowId, col, oldValue, newValue, wasModified: modifiedCells.has(key) });
      if (nextData[row] === csvData[row]) nextData[row] = [...csvData[row]];
      nextData[row][col] = newValue;
      nextModified.add(key);
    }
    if (actions.length === 0) return;
    csvData = nextData;
    modifiedCells = nextModified;
    recordAction({ type: 'batch', actions });
  }

  function handleSearchClose() {
    searchVisible = false;
    searchMatches = [];
    searchCurrentIndex = -1;
  }

  function openGotoRow() {
    gotoRowVisible = true;
    gotoRowValue = '';
    tick().then(() => {
      const input = document.querySelector('.goto-input');
      if (input) input.focus();
    });
  }

  function closeGotoRow() {
    gotoRowVisible = false;
    gotoRowValue = '';
  }

  async function handleGotoRow() {
    const num = parseInt(gotoRowValue, 10);
    if (isNaN(num) || num < 1) return;
    const targetRow = num - 1;
    if (targetRow >= csvData.length) return;
    await ensureRangeLoaded(targetRow, targetRow + 1);
    moveSelection(targetRow, selectedCell.col >= 0 ? selectedCell.col : 0);
    closeGotoRow();
  }

  onMount(() => {
    let ro;
    let conflictTimer;
    let resizeHandler;
    const unhandledErrorHandler = (event) => {
      void reportClientError('window.error', event?.error ?? event?.message);
    };
    const unhandledRejectionHandler = (event) => {
      void reportClientError('window.unhandledrejection', event?.reason);
    };
    OnFileDrop((_x, _y, paths) => {
      if (paths?.[0]) void openPath(paths[0]);
    }, false);
    const cancelMenuOpenListener = EventsOn('tbl:menu-open', () => {
      void handleOpenFileDialog();
    });
    const cancelMenuSaveListener = EventsOn('tbl:menu-save', () => {
      void handleSave();
    });
    const cancelMenuSaveAsListener = EventsOn('tbl:menu-save-as', () => {
      void handleSaveAs();
    });
    const cancelMenuReloadListener = EventsOn('tbl:menu-reload', () => {
      void handleRefresh();
    });
    const cancelMenuPreferencesListener = EventsOn('tbl:menu-preferences', () => {
      openPreferencesDialog();
    });

    void (async () => {
      fileBusy = true;
      try {
        await Promise.all([refreshAppReleaseInfo(), refreshDiagnosticsInfo(), loadData(), refreshFileContext()]);
      } finally {
        fileBusy = false;
      }
      void refreshAppUpdateInfo();
      void ensureVisibleRangeLoaded(visibleStart, visibleEnd);

      if (tableContainer) {
        containerHeight = tableContainer.clientHeight;
        ro = new ResizeObserver((entries) => {
          for (const entry of entries) {
            containerHeight = entry.contentRect.height;
          }
        });
        ro.observe(tableContainer);
      }

      conflictTimer = setInterval(() => {
        void refreshExternalConflictState();
      }, 5000);

      resizeHandler = () => {
        scheduleWindowPreferenceSave();
      };
      window.addEventListener('resize', resizeHandler);
    })();
    window.addEventListener('error', unhandledErrorHandler);
    window.addEventListener('unhandledrejection', unhandledRejectionHandler);

    return () => {
      if (importPreviewTimer) {
        clearTimeout(importPreviewTimer);
      }
      if (windowPrefTimer) {
        clearTimeout(windowPrefTimer);
      }
      OnFileDropOff();
      cancelMenuOpenListener?.();
      cancelMenuSaveListener?.();
      cancelMenuSaveAsListener?.();
      cancelMenuReloadListener?.();
      cancelMenuPreferencesListener?.();
      if (conflictTimer) {
        clearInterval(conflictTimer);
      }
      if (resizeHandler) {
        window.removeEventListener('resize', resizeHandler);
      }
      window.removeEventListener('error', unhandledErrorHandler);
      window.removeEventListener('unhandledrejection', unhandledRejectionHandler);
      ro?.disconnect();
    };
  });
</script>

<svelte:window on:keydown={handleGlobalKeyDown} on:mousemove={handleWindowMouseMove} on:mouseup={handleWindowMouseUp} />

<main>
  {#if sheetInfo.enabled && sheetInfo.sheets.length > 1}
    <div class="sheet-switcher" aria-label="Sheets">
      {#each sheetInfo.sheets as sheetName}
        <button
          class="sheet-tab"
          class:sheet-tab-active={sheetInfo.current === sheetName}
          on:click={() => handleSheetSwitch(sheetName)}
        >
          {sheetName}
        </button>
      {/each}
    </div>
  {/if}

  {#if currentFile.readOnly}
    <div class="readonly-banner">
      Diese Datei ist schreibgeschützt. Mit „Speichern unter“ kannst du eine bearbeitbare Kopie anlegen.
    </div>
  {/if}

  {#if currentFile.loaded && preferences.showFileInspector}
    <section class="file-inspector" aria-label="Dateiinfos">
      <div class="file-inspector-main">
        <div class="file-inspector-title-row">
          <strong class="file-inspector-name">{fileInspector.name || currentFile.name}</strong>
          <span class="file-inspector-path" title={fileInspector.path || currentFile.path}>{fileInspector.path || currentFile.path}</span>
        </div>
      </div>
      <div class="file-inspector-meta">
        <span class="inspector-chip">{(fileInspector.format || '-').toUpperCase()}</span>
        {#if fileInspector.delimiter && fileInspector.delimiter !== 'auto' && ['csv', 'tsv'].includes(fileInspector.format)}
          <span class="inspector-chip">Delimiter: {fileInspector.delimiter === 'tab' ? 'Tab' : fileInspector.delimiter}</span>
        {/if}
        {#if fileInspector.encoding}
          <span class="inspector-chip">Encoding: {fileInspector.encoding}</span>
        {/if}
        {#if fileInspector.activeSheet}
          <span class="inspector-chip">Sheet: {fileInspector.activeSheet}</span>
        {/if}
        <span class="inspector-chip">{fileInspector.rowCount} Zeilen</span>
        <span class="inspector-chip">{fileInspector.columnCount} Spalten</span>
        <span class="inspector-chip">{formatByteSize(fileInspector.sizeBytes)}</span>
        {#if fileInspector.readOnly}
          <span class="inspector-chip inspector-chip-warning">Nur Lesen</span>
        {/if}
      </div>
    </section>
  {/if}

  {#if hiddenColumns.size > 0}
    <div class="hidden-columns-bar">
      <span class="hidden-columns-label">Ausgeblendet</span>
      {#each headers as header, actualColIndex}
        {#if hiddenColumns.has(actualColIndex)}
          <button class="hidden-column-chip" on:click={() => showHiddenColumn(actualColIndex)}>
            {columnLetter(actualColIndex)} {header || `Spalte ${actualColIndex + 1}`}
          </button>
        {/if}
      {/each}
      <button class="hidden-columns-reset" on:click={showAllHiddenColumns}>Alle anzeigen</button>
    </div>
  {/if}

  <!-- ── Table ── -->
  <div
    class="table-container"
    inert={fileBusy || progressState.active}
    bind:this={tableContainer}
    on:scroll={handleScroll}
  >
    {#if headers.length > 0}
      <table>
        <thead>
          <tr>
            <th class="row-num-header">#</th>
            {#each visibleColumnIndices as actualColIndex, visibleColPos}
              <th
                style={`min-width:${columnWidths[actualColIndex]}ch; width:${columnWidths[actualColIndex]}ch; ${isFrozenVisibleColumn(visibleColPos) ? `left:${stickyOffsetForVisibleColumn(visibleColPos)}px;` : ''}`}
                class:filtered-header={!!columnFilters[actualColIndex]}
                class:frozen-col={isFrozenVisibleColumn(visibleColPos)}
                on:contextmenu={(e) => openHeaderContextMenu(e, actualColIndex)}
                on:dblclick={() => startHeaderRename(actualColIndex)}
              >
                {#if editingHeaderCol === actualColIndex}
                  <input
                    class="header-edit-input"
                    type="text"
                    bind:value={editingHeaderValue}
                    on:keydown={(event) => {
                      if (event.key === 'Enter') commitHeaderRename(actualColIndex);
                      if (event.key === 'Escape') cancelHeaderRename();
                    }}
                    on:blur={() => commitHeaderRename(actualColIndex)}
                  />
                {:else}
                  <span class="header-letter">{columnLetter(actualColIndex)}</span>
                  <span class="header-label">{headers[actualColIndex]}</span>
                {/if}
                {#if columnFilters[actualColIndex]}
                  <span class="header-filter-badge" title={`Filter aktiv: ${columnFilters[actualColIndex].mode}`}>Filter</span>
                {/if}
                <button
                  type="button"
                  class="header-resize-handle"
                  aria-label={`Spaltenbreite von ${headers[actualColIndex] ?? `Spalte ${actualColIndex + 1}`} anpassen`}
                  on:mousedown={(event) => beginColumnResize(event, actualColIndex)}
                ></button>
              </th>
            {/each}
          </tr>
        </thead>
        <tbody>
          {#if topSpacerHeight > 0}
            <tr class="spacer-row" aria-hidden="true">
              <td style="height:{topSpacerHeight}px" colspan={visibleColumnCount + 1}></td>
            </tr>
          {/if}

          {#each visibleRows as visibleRow (rowIds[visibleRow.index] ?? `placeholder-${visibleRow.index}`)}
            {@const absRow = visibleRow.index}
            {@const row = visibleRow.row}
            <tr
              data-row-index={absRow}
              class:selected-row={selectedCell.row === absRow}
              class:selected-row-full={selectedCell.row === absRow && selectedCell.col === -1}
              class:deleted-row={!!rowIds[absRow] && deletedRowIds.has(rowIds[absRow])}
              class:loading-row={!visibleRow.loaded}
              data-new-row={newRowIds.has(rowIds[absRow])}
              on:contextmenu={(e) => openRowContextMenu(e, absRow)}
            >
              <!-- svelte-ignore a11y-click-events-have-key-events -->
              <td
                class="row-num"
                on:mousedown={() => handleRowSelect(absRow)}
              >{absRow + 1}</td>
              {#each visibleColumnIndices as actualColIndex, visibleColPos}
                <td
                  style={isFrozenVisibleColumn(visibleColPos) ? `left:${stickyOffsetForVisibleColumn(visibleColPos)}px;` : ''}
                  class:frozen-col={isFrozenVisibleColumn(visibleColPos)}
                  class:selected-cell={selectedCell.row === absRow && selectedCell.col === actualColIndex}
                  class:selected-range={isCellInSelection(absRow, actualColIndex)}
                  class:selection-anchor={isSelectionAnchorCell(absRow, actualColIndex)}
                  class:modified-cell={modifiedCells.has(cellKey(absRow, actualColIndex))}
                  class:search-match={searchMatchSet.has(`${absRow},${actualColIndex}`)}
                  class:search-current={searchCurrentIndex >= 0 && searchMatches[searchCurrentIndex]?.row === absRow && searchMatches[searchCurrentIndex]?.col === actualColIndex}
                  on:mousedown={(event) => handleCellMouseDown(event, absRow, actualColIndex)}
                  on:mouseenter={(event) => handleCellMouseEnter(event, absRow, actualColIndex)}
                  on:dblclick={() => handleCellDoubleClick(absRow, actualColIndex, row[actualColIndex] ?? '')}
                  on:keydown={(e) => handleCellKeyActivate(e, absRow, actualColIndex, row[actualColIndex] ?? '')}
                >
                  {#if editingCell.row === absRow && editingCell.col === actualColIndex}
                    <div class="editing-cell">
                      <input
                        type="text"
                        bind:value={editingValue}
                        on:keydown={(e) => handleKeyDown(e, absRow, actualColIndex)}
                        on:blur={() => handleBlur(absRow, actualColIndex)}
                      />
                    </div>
                  {:else}
                    <span class:cell-loading={!visibleRow.loaded} class="cell-text">{visibleRow.loaded ? (row[actualColIndex] ?? '') : '…'}</span>
                  {/if}
                </td>
              {/each}
            </tr>
          {/each}

          {#if bottomSpacerHeight > 0}
            <tr class="spacer-row" aria-hidden="true">
              <td style="height:{bottomSpacerHeight}px" colspan={visibleColumnCount + 1}></td>
            </tr>
          {/if}

          <tr class="append-row">
            <td class="row-num"></td>
            <td class="append-cell" colspan={visibleColumnCount}>
              <button
                class="append-btn"
                on:click={handleAppendRow}
                title="Neue Zeile hinzufügen"
                aria-label="Neue Zeile unten hinzufügen"
              >
                <Plus class="append-icon" aria-hidden="true" />
                <span>Zeile hinzufügen</span>
              </button>
            </td>
          </tr>
        </tbody>
      </table>
      {#if isLoading}
        <div class="loading-toast">
          <div class="loading-dot"></div>
          <span>Lade Daten</span>
        </div>
      {/if}
    {:else if currentFile.loaded}
      <div class="empty-state">
        <div class="empty-glyph">
          <svg width="40" height="40" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.5" stroke-linecap="round" stroke-linejoin="round">
            <path d="M14.5 2H6a2 2 0 0 0-2 2v16a2 2 0 0 0 2 2h12a2 2 0 0 0 2-2V7.5L14.5 2z"/>
            <polyline points="14 2 14 8 20 8"/>
            <line x1="8" y1="13" x2="16" y2="13"/>
          </svg>
        </div>
        <p class="empty-title">Datei ist leer</p>
        <p class="empty-hint">{currentFile.name} enthält aktuell keine sichtbaren Tabellendaten</p>
        <div class="empty-actions">
          <button class="empty-open-btn" on:click={handleOpenFileDialog}>
            Andere Datei öffnen
          </button>
        </div>
      </div>
    {:else}
      <div class="empty-state">
        <div class="empty-glyph">
          <svg width="40" height="40" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.5" stroke-linecap="round" stroke-linejoin="round">
            <path d="M14.5 2H6a2 2 0 0 0-2 2v16a2 2 0 0 0 2 2h12a2 2 0 0 0 2-2V7.5L14.5 2z"/>
            <polyline points="14 2 14 8 20 8"/>
            <line x1="16" y1="13" x2="8" y2="13"/>
            <line x1="16" y1="17" x2="8" y2="17"/>
            <line x1="10" y1="9" x2="8" y2="9"/>
          </svg>
        </div>
        <p class="empty-title">Keine Datei geladen</p>
        <p class="empty-hint">Datei per Dialog öffnen oder direkt auf das Fenster ziehen</p>
        <div class="empty-actions">
          <button class="empty-open-btn" on:click={handleOpenFileDialog}>
            Datei öffnen
          </button>
        </div>
        {#if recentFiles.length > 0}
          <div class="recent-files">
            <p class="recent-files-title">Zuletzt geöffnet</p>
            <div class="recent-files-list">
              {#each recentFiles as file}
                <button class="recent-file-btn" on:click={() => openPath(file.path)}>
                  <span class="recent-file-name">{file.name}</span>
                  <span class="recent-file-path">{file.path}</span>
                </button>
              {/each}
            </div>
          </div>
        {:else}
          <code class="empty-code">tbl datei.csv</code>
        {/if}
      </div>
    {/if}
  </div>

  <!-- ── Status Bar ── -->
  <StatusBar
    {statusMessage}
    {statusType}
    {selectionLabel}
    activeSheet={sheetInfo.enabled ? sheetInfo.current : ''}
    {totalRows}
    visibleRowsCount={visibleRowCount}
    hasExternalConflict={externalConflict.changed}
    isReadOnly={currentFile.readOnly}
    {datasetPartiallyLoaded}
    progressActive={progressState.active}
    progressLabel={progressState.label}
    progressDetail={progressState.detail}
    {progressPercent}
    canCancelProgress={progressState.cancellable}
    undoCount={undoCountVal}
    {modifiedCount}
    {newCount}
    {deletedCount}
    {hasUnsavedChanges}
    on:cancelprogress={cancelActiveProgress}
    appVersion={appReleaseInfo.version}
    isDevBuild={appReleaseInfo.isDev}
    canOpenUpdates={!!(appUpdateInfo.releaseURL || appReleaseInfo.releaseURL)}
    updateAvailable={appUpdateInfo.available}
    latestVersion={appUpdateInfo.latestVersion}
    on:openupdates={openReleasePage}
  />
</main>

<!-- ── Floating Toolbar ── -->
<FloatingToolbar
  busy={fileBusy || progressState.active}
  canSaveAs={headers.length > 0}
  canUndo={undoCountVal > 0}
  canRedo={redoCountVal > 0}
  {canRemoveRow}
  {hasUnsavedChanges}
  isReadOnly={currentFile.readOnly}
  searchActive={searchVisible}
  {saveFlash}
  on:open={handleOpenFileDialog}
  on:save={handleSave}
  on:saveAs={handleSaveAs}
  on:reload={handleRefresh}
  on:addRow={() => canAddRow ? handleAddRowBelow() : handleAppendRow()}
  on:removeRow={handleRemoveRow}
  on:search={() => toggleSearch(false)}
  on:undo={undo}
  on:redo={redo}
/>

<!-- ── Context Menu ── -->
<ContextMenu
  items={ctxMenu.items}
  x={ctxMenu.x}
  y={ctxMenu.y}
  visible={ctxMenu.visible}
  on:select={handleCtxSelect}
  on:close={closeCtxMenu}
/>

{#if filterEditor.visible}
  <!-- svelte-ignore a11y-click-events-have-key-events -->
  <div class="filter-editor-overlay" role="presentation" on:click={closeFilterEditor}>
    <div
      class="filter-editor"
      role="dialog"
      tabindex="-1"
      aria-label="Spaltenfilter"
      style={`left:${filterEditor.x}px;top:${filterEditor.y}px`}
      on:click|stopPropagation
    >
      <p class="filter-editor-title">Filter für {headers[filterEditor.colIndex] ?? 'Spalte'}</p>
      <label class="filter-field">
        <span>Typ</span>
        <select bind:value={filterEditor.mode}>
          {#each filterModes as option}
            <option value={option.value}>{option.label}</option>
          {/each}
        </select>
      </label>
      {#if !['empty', 'not-empty'].includes(filterEditor.mode)}
        <label class="filter-field">
          <span>Wert</span>
          <input
            type="text"
            bind:value={filterEditor.value}
            placeholder="Filterwert"
            on:keydown={(event) => {
              if (event.key === 'Enter') {
                event.preventDefault();
                applyCurrentFilter();
              } else if (event.key === 'Escape') {
                event.preventDefault();
                closeFilterEditor();
              }
            }}
          />
        </label>
      {/if}
      <div class="filter-actions">
        <button class="filter-btn filter-btn-secondary" on:click={() => clearColumnFilter()}>Entfernen</button>
        <button class="filter-btn filter-btn-primary" on:click={applyCurrentFilter}>Anwenden</button>
      </div>
    </div>
  </div>
{/if}

{#if importDialog.visible}
  <!-- svelte-ignore a11y-click-events-have-key-events -->
  <div class="import-overlay" role="presentation" on:click={closeImportDialog}>
    <div class="import-dialog" role="dialog" tabindex="-1" aria-label="Importvorschau" on:click|stopPropagation>
      <div class="import-header">
        <div>
          <p class="import-eyebrow">Importvorschau</p>
          <h2>{currentFile.loaded ? 'Neue Datei importieren' : 'Datei importieren'}</h2>
          <p class="import-path">{importDialog.path}</p>
        </div>
      </div>

      <div class="import-controls">
        <label class="import-field">
          <span>Delimiter</span>
          <select
            bind:value={importDialog.options.delimiter}
            on:change={() => {
              importDialog = { ...importDialog };
              scheduleImportPreviewRefresh();
            }}
          >
            <option value="auto">Automatisch</option>
            <option value=",">Komma</option>
            <option value=";">Semikolon</option>
            <option value="tab">Tab</option>
            <option value="custom">Benutzerdefiniert</option>
          </select>
        </label>

        {#if importDialog.options.delimiter === 'custom'}
          <label class="import-field">
            <span>Zeichen</span>
            <input
              type="text"
              maxlength="1"
              bind:value={importDialog.options.customDelimiter}
              on:input={() => {
                importDialog = { ...importDialog };
                scheduleImportPreviewRefresh();
              }}
            />
          </label>
        {/if}

        <label class="import-field">
          <span>Encoding</span>
          <select
            bind:value={importDialog.options.encoding}
            on:change={() => {
              importDialog = { ...importDialog };
              scheduleImportPreviewRefresh();
            }}
          >
            <option value="utf-8">UTF-8</option>
            <option value="utf-8-bom">UTF-8 with BOM</option>
            <option value="windows-1252">Windows-1252</option>
            <option value="iso-8859-1">ISO-8859-1</option>
          </select>
        </label>
      </div>

      <div class="import-preview">
        {#if importDialog.loading}
          <p class="import-placeholder">Vorschau wird geladen …</p>
        {:else if importDialog.error}
          <p class="import-placeholder import-error">{importDialog.error}</p>
        {:else if importDialog.previewRows.length === 0}
          <p class="import-placeholder">Keine Vorschau verfügbar</p>
        {:else}
          <table class="import-preview-table">
            <tbody>
              {#each importDialog.previewRows as previewRow, rowIndex}
                <tr class:import-preview-header={rowIndex === 0}>
                  {#each previewRow as previewCell}
                    <td>{previewCell}</td>
                  {/each}
                </tr>
              {/each}
            </tbody>
          </table>
        {/if}
      </div>

      <div class="import-actions">
        <button class="filter-btn filter-btn-secondary" on:click={closeImportDialog}>Abbrechen</button>
        <button class="filter-btn filter-btn-primary" disabled={fileBusy || importDialog.loading || !!importDialog.error} on:click={confirmImportOpen}>
          Importieren
        </button>
      </div>
    </div>
  </div>
{/if}

{#if conflictDialog.visible}
  <!-- svelte-ignore a11y-click-events-have-key-events -->
  <div class="import-overlay" role="presentation" on:click={closeConflictDialog}>
    <div class="conflict-dialog" role="dialog" tabindex="-1" aria-label="Speicherkonflikt" on:click|stopPropagation>
      <p class="import-eyebrow">Externe Änderung erkannt</p>
      <h2 class="conflict-title">Dateikonflikt vor dem nächsten Schritt</h2>
      <p class="conflict-copy">{conflictDialog.message}</p>
      <p class="conflict-copy">Du kannst die externe Version neu laden, lokal unter neuem Namen speichern oder die Datei trotzdem überschreiben.</p>
      <div class="conflict-actions">
        <button class="filter-btn filter-btn-secondary" on:click={closeConflictDialog}>Abbrechen</button>
        <button class="filter-btn filter-btn-secondary" on:click={handleConflictReload}>Neu laden</button>
        <button class="filter-btn filter-btn-secondary" on:click={() => { closeConflictDialog(); void handleSaveAs(); }}>Speichern unter</button>
        <button class="filter-btn filter-btn-primary" on:click={handleConflictOverwrite}>Trotzdem überschreiben</button>
      </div>
    </div>
  </div>
{/if}

{#if preferencesDialogVisible}
  <!-- svelte-ignore a11y-click-events-have-key-events -->
  <div class="import-overlay" role="presentation" on:click={closePreferencesDialog}>
    <div class="preferences-dialog" role="dialog" tabindex="-1" aria-label="Einstellungen" on:click|stopPropagation>
      <p class="import-eyebrow">Einstellungen</p>
      <h2 class="conflict-title">Standardwerte und App-Verhalten</h2>

      <div class="preferences-grid">
        <label class="import-field">
          <span>Standard-Delimiter</span>
          <select bind:value={preferencesDraft.preferredDelimiter}>
            <option value="auto">Automatisch</option>
            <option value=",">Komma</option>
            <option value=";">Semikolon</option>
            <option value="tab">Tab</option>
          </select>
        </label>

        <label class="import-field">
          <span>Bevorzugtes Encoding</span>
          <select bind:value={preferencesDraft.preferredEncoding}>
            <option value="utf-8">UTF-8</option>
            <option value="utf-8-bom">UTF-8 with BOM</option>
            <option value="windows-1252">Windows-1252</option>
            <option value="iso-8859-1">ISO-8859-1</option>
          </select>
        </label>

        <label class="preferences-toggle">
          <input type="checkbox" bind:checked={preferencesDraft.showFileInspector} />
          <span>Datei-Inspector standardmäßig anzeigen</span>
        </label>
      </div>

      <div class="preferences-meta">
        <div class="preferences-meta-card">
          <span class="preferences-meta-label">Letztes Verzeichnis</span>
          <code>{preferences.lastOpenDirectory || 'Noch nicht gesetzt'}</code>
        </div>
        <div class="preferences-meta-card">
          <span class="preferences-meta-label">Fenstergröße</span>
          <code>{preferences.windowWidth || 1024} × {preferences.windowHeight || 768}</code>
        </div>
        <div class="preferences-meta-card">
          <span class="preferences-meta-label">App-Version</span>
          <code>{appReleaseInfo.version}{appReleaseInfo.commit ? ` (${appReleaseInfo.commit})` : ''}</code>
          {#if appUpdateInfo.checked}
            <p class="preferences-diagnostics-copy">
              {#if appUpdateInfo.available}
                Update verfügbar: {appUpdateInfo.latestVersion}
              {:else if appUpdateInfo.error}
                Update-Prüfung fehlgeschlagen: {appUpdateInfo.error}
              {:else}
                Kein neueres Release gefunden
              {/if}
            </p>
          {:else}
            <p class="preferences-diagnostics-copy">Für diesen Build ist keine öffentliche Updatequelle eingerichtet.</p>
          {/if}
          <div class="preferences-diagnostics-actions">
            {#if appUpdateInfo.checked}
              <button class="preferences-link-btn" on:click={() => refreshAppUpdateInfo(true)}>Jetzt prüfen</button>
            {/if}
            <button class="preferences-link-btn preferences-link-btn-secondary" on:click={openReleasePage}>Release-Hinweise öffnen</button>
          </div>
        </div>
        <div class="preferences-meta-card">
          <span class="preferences-meta-label">Diagnose & Logs</span>
          <code>{diagnosticsInfo.logPath || 'Log-Datei wird beim ersten Fehler angelegt'}</code>
          <p class="preferences-diagnostics-copy">{diagnosticsInfo.privacyNotice}</p>
          <div class="preferences-diagnostics-actions">
            <button class="preferences-link-btn" on:click={copyDiagnosticsReport}>Fehlerbericht kopieren</button>
            <button class="preferences-link-btn preferences-link-btn-secondary" on:click={openDiagnosticsFolder}>Logs öffnen</button>
          </div>
        </div>
      </div>

      <div class="conflict-actions">
        <button class="filter-btn filter-btn-secondary" on:click={closePreferencesDialog}>Abbrechen</button>
        <button class="filter-btn filter-btn-primary" on:click={handleSavePreferences}>Speichern</button>
      </div>
    </div>
  </div>
{/if}

<!-- ── Search Bar ── -->
<SearchBar
  bind:visible={searchVisible}
  showReplace={searchShowReplace}
  {csvData}
  {filteredRowIndices}
  {visibleColumnIndices}
  {deletedRowIds}
  {rowIds}
  on:matchesChanged={handleSearchMatchesChanged}
  on:navigate={handleSearchNavigate}
  on:replace={handleSearchReplace}
  on:replaceAll={handleSearchReplaceAll}
  on:close={handleSearchClose}
/>

<!-- ── GoTo Row Overlay ── -->
{#if gotoRowVisible}
  <!-- svelte-ignore a11y-click-events-have-key-events -->
  <div class="goto-overlay" role="presentation" on:click|self={closeGotoRow}>
    <div class="goto-box">
      <label class="goto-label" for="goto-row-input">Gehe zu Zeile</label>
      <input
        id="goto-row-input"
        class="goto-input"
        type="number"
        min="1"
        max={csvData.length}
        placeholder="Zeilennummer"
        bind:value={gotoRowValue}
        on:keydown={(e) => {
          if (e.key === 'Enter') { e.preventDefault(); handleGotoRow(); }
          if (e.key === 'Escape') { e.preventDefault(); closeGotoRow(); }
        }}
      />
    </div>
  </div>
{/if}

<style>
  /* ═══════════════════════════════════════════
     TBL — "Void" Theme Styles
     ═══════════════════════════════════════════ */

  /* ── Layout Shell ── */
  main {
    height: 100vh;
    display: flex;
    flex-direction: column;
    overflow: hidden;
    background: var(--bg-base);
  }

  .sheet-switcher {
    flex: 0 0 auto;
    display: flex;
    align-items: center;
    gap: 8px;
    padding: 10px 12px 8px;
    border-bottom: 1px solid var(--border-subtle);
    background:
      linear-gradient(180deg, rgba(139, 92, 246, 0.08) 0%, rgba(139, 92, 246, 0) 100%),
      var(--bg-base);
    overflow-x: auto;
  }

  .sheet-tab {
    appearance: none;
    border: 1px solid var(--border);
    background: var(--bg-elevated);
    color: var(--text-secondary);
    border-radius: 999px;
    padding: 6px 12px;
    font-family: var(--font-ui);
    font-size: 12px;
    font-weight: 600;
    cursor: pointer;
    white-space: nowrap;
    transition: background var(--ease-fast), color var(--ease-fast), border-color var(--ease-fast);
  }

  .sheet-tab:hover {
    background: var(--bg-hover);
    color: var(--text-primary);
  }

  .sheet-tab-active {
    background: var(--accent-dim);
    border-color: var(--accent);
    color: var(--accent-strong);
  }

  .readonly-banner {
    flex: 0 0 auto;
    padding: 10px 14px;
    border-bottom: 1px solid rgba(251, 191, 36, 0.18);
    background: rgba(251, 191, 36, 0.1);
    color: var(--status-warning);
    font-family: var(--font-ui);
    font-size: 12px;
    font-weight: 600;
  }

  .file-inspector {
    flex: 0 0 auto;
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    justify-content: space-between;
    gap: 10px 14px;
    padding: 10px 14px;
    border-bottom: 1px solid var(--border-subtle);
    background:
      linear-gradient(180deg, rgba(255, 255, 255, 0.03), transparent),
      var(--bg-surface);
  }

  .file-inspector-main {
    min-width: 0;
    flex: 1 1 320px;
  }

  .file-inspector-title-row {
    display: flex;
    flex-direction: column;
    gap: 2px;
    min-width: 0;
  }

  .file-inspector-name {
    color: var(--text-primary);
    font-family: var(--font-ui);
    font-size: 13px;
    font-weight: 700;
  }

  .file-inspector-path {
    color: var(--text-muted);
    font-family: var(--font-mono);
    font-size: 11px;
    white-space: nowrap;
    overflow: hidden;
    text-overflow: ellipsis;
  }

  .file-inspector-meta {
    display: flex;
    flex-wrap: wrap;
    gap: 8px;
    justify-content: flex-end;
  }

  .hidden-columns-bar {
    flex: 0 0 auto;
    display: flex;
    align-items: center;
    flex-wrap: wrap;
    gap: 8px;
    padding: 8px 14px;
    border-bottom: 1px solid var(--border-subtle);
    background: rgba(255, 255, 255, 0.02);
  }

  .hidden-columns-label {
    color: var(--text-muted);
    font-family: var(--font-ui);
    font-size: 11px;
    font-weight: 700;
    text-transform: uppercase;
    letter-spacing: 0.08em;
  }

  .hidden-column-chip,
  .hidden-columns-reset {
    appearance: none;
    border: 1px solid var(--border);
    border-radius: 999px;
    padding: 4px 9px;
    background: var(--bg-elevated);
    color: var(--text-secondary);
    font-family: var(--font-ui);
    font-size: 11px;
    font-weight: 600;
    cursor: pointer;
  }

  .inspector-chip {
    display: inline-flex;
    align-items: center;
    padding: 4px 8px;
    border-radius: 999px;
    border: 1px solid var(--border);
    background: var(--bg-elevated);
    color: var(--text-secondary);
    font-family: var(--font-ui);
    font-size: 11px;
    font-weight: 600;
  }

  .inspector-chip-warning {
    color: var(--status-warning);
    border-color: rgba(251, 191, 36, 0.26);
    background: rgba(251, 191, 36, 0.1);
  }

  /* ── Table Container ── */
  .table-container {
    overflow: auto;
    flex: 1 1 auto;
    min-height: 0;
    padding-bottom: 52px;
    font-family: var(--font-mono);
    font-size: 13px;
    font-weight: 400;
    line-height: 1.45;
    background: var(--bg-base);
  }

  table {
    border-collapse: collapse;
    width: 100%;
    background: var(--bg-base);
    color: var(--text-primary);
  }

  /* ── Header ── */
  th {
    background: var(--bg-elevated);
    position: sticky;
    top: 0;
    z-index: 10;
    color: var(--text-secondary);
    font-family: var(--font-ui);
    font-size: 11px;
    font-weight: 600;
    letter-spacing: 0.04em;
    text-transform: uppercase;
    padding: 7px 12px;
    text-align: left;
    white-space: nowrap;
    border-bottom: 1px solid var(--border);
    border-right: 1px solid var(--border-subtle);
    user-select: none;
    background-clip: padding-box;
    transition: background var(--ease-fast), color var(--ease-fast);
  }

  th:last-child {
    border-right: none;
  }

  th:hover {
    background: var(--bg-hover);
    color: var(--text-primary);
  }

  .header-label {
    display: inline-flex;
    align-items: center;
    gap: 8px;
    max-width: calc(100% - 18px);
    overflow: hidden;
    text-overflow: ellipsis;
    vertical-align: middle;
  }

  .header-letter {
    display: inline-flex;
    margin-right: 8px;
    color: var(--text-muted);
    font-size: 9px;
    font-weight: 700;
    letter-spacing: 0.1em;
    vertical-align: middle;
  }

  .header-edit-input {
    width: calc(100% - 12px);
    border: 1px solid var(--accent);
    border-radius: 8px;
    background: var(--bg-base);
    color: var(--text-primary);
    padding: 5px 8px;
    font: inherit;
  }

  .filtered-header {
    color: var(--accent-strong);
    background: rgba(96, 165, 250, 0.08);
  }

  .header-filter-badge {
    display: inline-flex;
    align-items: center;
    margin-left: 8px;
    padding: 1px 6px;
    border-radius: 999px;
    background: rgba(96, 165, 250, 0.18);
    color: var(--accent-strong);
    font-size: 9px;
    font-weight: 700;
    letter-spacing: 0.06em;
  }

  .header-resize-handle {
    appearance: none;
    border: none;
    padding: 0;
    background: transparent;
    position: absolute;
    top: 0;
    right: -3px;
    width: 8px;
    height: 100%;
    cursor: col-resize;
    z-index: 20;
  }

  .header-resize-handle::after {
    content: '';
    position: absolute;
    top: 7px;
    bottom: 7px;
    left: 50%;
    width: 2px;
    transform: translateX(-50%);
    background: rgba(255, 255, 255, 0.08);
    border-radius: 999px;
  }

  th.frozen-col,
  td.frozen-col {
    position: sticky;
    background-clip: padding-box;
  }

  th.frozen-col {
    z-index: 14;
    box-shadow: 1px 0 0 var(--border-subtle), 8px 0 14px rgba(9, 12, 18, 0.18);
  }

  td.frozen-col {
    z-index: 6;
    background: color-mix(in srgb, var(--bg-base) 92%, white 8%);
    box-shadow: 1px 0 0 var(--border-subtle), 8px 0 14px rgba(9, 12, 18, 0.12);
  }

  /* ── Row Numbers ── */
  .row-num-header {
    position: sticky;
    top: 0;
    left: 0;
    z-index: 11;
    background: var(--bg-elevated);
    background-clip: padding-box;
    border-right: 1px solid var(--border);
    padding: 7px 10px;
    text-align: center;
    min-width: 0;
    width: 1px;
  }

  .row-num-header:hover {
    background: var(--bg-elevated);
    color: var(--text-muted);
  }

  .row-num {
    color: var(--text-muted);
    font-family: var(--font-mono);
    font-size: 11px;
    font-variant-numeric: tabular-nums;
    padding: 5px 10px !important;
    border-right: 1px solid var(--border-subtle) !important;
    text-align: right;
    position: sticky;
    left: 0;
    z-index: 5;
    background: var(--bg-base);
    user-select: none;
    cursor: pointer;
    transition: color var(--ease-fast), background var(--ease-fast);
    white-space: nowrap;
    overflow: visible;
    width: 1px;
  }

  .row-num:hover {
    color: var(--text-secondary);
    background: var(--bg-hover) !important;
  }

  tbody tr {
    transition: background var(--ease-fast);
  }

  .spacer-row td {
    padding: 0 !important;
    border: none !important;
    background: transparent !important;
    line-height: 0;
  }

  .selected-row > .row-num {
    color: var(--accent-strong);
    background: var(--row-number-selected) !important;
    border-right-color: var(--border) !important;
  }

  .deleted-row > .row-num {
    color: var(--row-deleted-text);
  }

  tr[data-new-row="true"] > .row-num {
    color: var(--status-success);
  }

  .append-row > .row-num {
    border-right: 1px solid var(--border-subtle) !important;
    border-bottom: none !important;
  }

  /* ── Cells ── */
  td {
    padding: 5px 12px;
    text-align: left;
    white-space: nowrap;
    overflow: hidden;
    text-overflow: ellipsis;
    border-bottom: 1px solid var(--border-subtle);
    border-right: 1px solid var(--border-subtle);
    cursor: pointer;
    user-select: none;
    position: relative;
    transition: background var(--ease-fast);
  }

  td:last-child {
    border-right: none;
  }

  .cell-text {
    pointer-events: none;
  }

  .cell-loading {
    color: var(--text-muted);
  }

  .loading-row td:not(.row-num) {
    background: rgba(255, 255, 255, 0.02);
  }

  /* ── Row Hover ── */
  tbody tr:hover td {
    background: rgba(255, 255, 255, 0.04);
  }

  tbody tr:hover td.frozen-col {
    background: color-mix(in srgb, rgba(255, 255, 255, 0.04) 65%, var(--bg-base) 35%);
  }

  /* ── Selected Row ── */
  .selected-row td {
    background: var(--row-selected-bg);
  }

  .selected-row td.frozen-col {
    background: color-mix(in srgb, var(--row-selected-bg) 88%, var(--bg-base) 12%);
  }

  .selected-range {
    background: rgba(96, 165, 250, 0.18) !important;
  }

  /* ── Selected Cell ── */
  .selected-cell {
    background: var(--cell-selected-bg) !important;
    box-shadow: inset 0 0 0 2px var(--cell-selected-border);
    color: #fff;
  }

  .selection-anchor::after {
    content: '';
    position: absolute;
    inset: 4px;
    border: 1px dashed rgba(255, 255, 255, 0.8);
    pointer-events: none;
    border-radius: 2px;
  }

  .filter-editor-overlay {
    position: fixed;
    inset: 0;
    z-index: 260;
  }

  .filter-editor {
    position: fixed;
    z-index: 261;
    min-width: 260px;
    display: flex;
    flex-direction: column;
    gap: 12px;
    padding: 14px;
    border-radius: 14px;
    border: 1px solid var(--border);
    background: var(--bg-elevated);
    box-shadow: var(--shadow-md);
  }

  .filter-editor-title {
    margin: 0;
    font-family: var(--font-ui);
    font-size: 13px;
    font-weight: 700;
    color: var(--text-primary);
  }

  .filter-field {
    display: flex;
    flex-direction: column;
    gap: 6px;
    font-family: var(--font-ui);
    font-size: 11px;
    color: var(--text-secondary);
  }

  .filter-field select,
  .filter-field input {
    appearance: none;
    border: 1px solid var(--border);
    border-radius: 10px;
    background: var(--bg-base);
    color: var(--text-primary);
    padding: 8px 10px;
    font: inherit;
  }

  .filter-actions {
    display: flex;
    justify-content: flex-end;
    gap: 8px;
  }

  .filter-btn {
    appearance: none;
    border-radius: 999px;
    padding: 7px 12px;
    font-family: var(--font-ui);
    font-size: 12px;
    font-weight: 600;
    cursor: pointer;
    border: 1px solid var(--border);
    transition: background var(--ease-fast), color var(--ease-fast), border-color var(--ease-fast);
  }

  .filter-btn-secondary {
    background: var(--bg-base);
    color: var(--text-secondary);
  }

  .filter-btn-primary {
    background: var(--accent-dim);
    border-color: var(--accent);
    color: var(--accent-strong);
  }

  .import-overlay {
    position: fixed;
    inset: 0;
    z-index: 280;
    display: grid;
    place-items: center;
    background: rgba(9, 12, 18, 0.42);
    backdrop-filter: blur(8px);
  }

  .import-dialog {
    width: min(920px, calc(100vw - 32px));
    max-height: calc(100vh - 48px);
    display: flex;
    flex-direction: column;
    gap: 16px;
    padding: 22px;
    border-radius: 20px;
    border: 1px solid var(--border);
    background:
      radial-gradient(circle at top right, rgba(96, 165, 250, 0.18), transparent 34%),
      var(--bg-elevated);
    box-shadow: var(--shadow-md);
    overflow: hidden;
  }

  .import-header h2 {
    margin: 4px 0 6px;
    font-family: var(--font-ui);
    font-size: 22px;
    line-height: 1.1;
    color: var(--text-primary);
  }

  .import-eyebrow,
  .import-path {
    margin: 0;
    color: var(--text-muted);
    font-family: var(--font-ui);
  }

  .import-eyebrow {
    font-size: 11px;
    font-weight: 700;
    letter-spacing: 0.12em;
    text-transform: uppercase;
  }

  .import-path {
    font-size: 12px;
    word-break: break-all;
  }

  .import-controls {
    display: grid;
    grid-template-columns: repeat(3, minmax(0, 1fr));
    gap: 12px;
  }

  .import-field {
    display: flex;
    flex-direction: column;
    gap: 6px;
    font-family: var(--font-ui);
    font-size: 11px;
    color: var(--text-secondary);
  }

  .import-field select,
  .import-field input {
    appearance: none;
    border: 1px solid var(--border);
    border-radius: 10px;
    background: var(--bg-base);
    color: var(--text-primary);
    padding: 8px 10px;
    font: inherit;
  }

  .import-preview {
    min-height: 260px;
    border: 1px solid var(--border);
    border-radius: 14px;
    overflow: auto;
    background: var(--bg-base);
  }

  .import-preview-table {
    width: 100%;
    border-collapse: collapse;
    font-family: var(--font-mono);
    font-size: 12px;
  }

  .import-preview-table td {
    padding: 8px 10px;
    border-right: 1px solid var(--border-subtle);
    border-bottom: 1px solid var(--border-subtle);
    white-space: nowrap;
  }

  .import-preview-header td {
    background: rgba(96, 165, 250, 0.08);
    color: var(--text-primary);
    font-weight: 700;
  }

  .import-placeholder {
    margin: 0;
    padding: 18px;
    color: var(--text-muted);
    font-family: var(--font-ui);
  }

  .import-error {
    color: var(--status-error);
  }

  .import-actions {
    display: flex;
    justify-content: flex-end;
    gap: 8px;
  }

  .conflict-dialog {
    width: min(640px, calc(100vw - 32px));
    display: flex;
    flex-direction: column;
    gap: 12px;
    padding: 22px;
    border-radius: 20px;
    border: 1px solid rgba(248, 113, 113, 0.24);
    background: var(--bg-elevated);
    box-shadow: var(--shadow-md);
  }

  .conflict-title,
  .conflict-copy {
    margin: 0;
  }

  .conflict-title {
    font-family: var(--font-ui);
    font-size: 24px;
    color: var(--text-primary);
  }

  .conflict-copy {
    color: var(--text-secondary);
    font-family: var(--font-ui);
    line-height: 1.5;
  }

  .conflict-actions {
    display: flex;
    flex-wrap: wrap;
    justify-content: flex-end;
    gap: 8px;
    margin-top: 4px;
  }

  .preferences-dialog {
    width: min(720px, calc(100vw - 32px));
    display: flex;
    flex-direction: column;
    gap: 16px;
    padding: 22px;
    border-radius: 20px;
    border: 1px solid var(--border);
    background: var(--bg-elevated);
    box-shadow: var(--shadow-md);
  }

  .preferences-grid {
    display: grid;
    grid-template-columns: repeat(2, minmax(0, 1fr));
    gap: 14px;
  }

  .preferences-toggle {
    display: flex;
    align-items: center;
    gap: 10px;
    grid-column: 1 / -1;
    color: var(--text-secondary);
    font-family: var(--font-ui);
    font-size: 12px;
    font-weight: 600;
  }

  .preferences-toggle input {
    accent-color: var(--accent);
  }

  .preferences-meta {
    display: grid;
    grid-template-columns: repeat(2, minmax(0, 1fr));
    gap: 12px;
  }

  .preferences-meta-card {
    display: flex;
    flex-direction: column;
    gap: 6px;
    padding: 12px;
    border-radius: 14px;
    border: 1px solid var(--border);
    background: var(--bg-base);
  }

  .preferences-meta-label {
    color: var(--text-muted);
    font-family: var(--font-ui);
    font-size: 11px;
    font-weight: 600;
  }

  .preferences-meta-card code {
    color: var(--text-primary);
    font-family: var(--font-mono);
    font-size: 12px;
    white-space: nowrap;
    overflow: hidden;
    text-overflow: ellipsis;
  }

  .preferences-link-btn {
    appearance: none;
    align-self: flex-start;
    border: 1px solid rgba(96, 165, 250, 0.26);
    border-radius: 999px;
    padding: 6px 10px;
    background: rgba(96, 165, 250, 0.12);
    color: var(--accent-strong);
    font-family: var(--font-ui);
    font-size: 11px;
    font-weight: 600;
    cursor: pointer;
  }

  .preferences-link-btn-secondary {
    border-color: var(--border);
    background: var(--bg-surface);
    color: var(--text-secondary);
  }

  .preferences-diagnostics-copy {
    margin: 0;
    color: var(--text-secondary);
    font-family: var(--font-ui);
    font-size: 12px;
    line-height: 1.45;
  }

  .preferences-diagnostics-actions {
    display: flex;
    flex-wrap: wrap;
    gap: 8px;
  }

  /* ── Full Row Selection ── */
  .selected-row-full td:not(.row-num) {
    background: var(--cell-selected-bg) !important;
    box-shadow: inset 0 -1px 0 var(--cell-selected-border), inset 0 1px 0 var(--cell-selected-border);
    color: #fff;
  }

  .selected-row-full td:not(.row-num):first-of-type {
    box-shadow: inset 0 -1px 0 var(--cell-selected-border), inset 0 1px 0 var(--cell-selected-border), inset 2px 0 0 var(--cell-selected-border);
  }

  .selected-row-full td:not(.row-num):last-child {
    box-shadow: inset 0 -1px 0 var(--cell-selected-border), inset 0 1px 0 var(--cell-selected-border), inset -2px 0 0 var(--cell-selected-border);
  }

  /* ── Modified Cell ── */
  .modified-cell {
    background: var(--cell-modified-bg) !important;
  }

  /* ── New Row ── */
  tr[data-new-row="true"] td {
    background: var(--row-new-bg) !important;
  }

  /* ── Deleted Row ── */
  .deleted-row td:not(.row-num) {
    background: var(--row-deleted-bg) !important;
    text-decoration: line-through;
    color: var(--row-deleted-text);
  }

  /* ── Editing Cell ── */
  .editing-cell {
    position: absolute;
    inset: 0;
    margin: 0;
    z-index: 15;
  }

  .editing-cell input {
    width: 100%;
    height: 100%;
    box-sizing: border-box;
    padding: 5px 12px;
    border: none;
    background: var(--bg-surface);
    color: var(--text-primary);
    font-family: var(--font-mono);
    font-size: 13px;
    outline: none;
    box-shadow: inset 0 0 0 2px var(--accent), 0 0 0 1px var(--accent-glow);
    position: absolute;
    inset: 0;
    caret-color: var(--accent-strong);
  }

  .editing-cell input:focus {
    background: var(--bg-surface);
  }

  /* ── Append Row ── */
  .append-cell {
    padding: 0 !important;
    border-bottom: none !important;
    border-right: none !important;
  }

  .append-btn {
    width: 100%;
    min-height: 32px;
    display: flex;
    align-items: center;
    gap: 8px;
    padding: 6px 12px;
    border: none;
    background: transparent;
    color: var(--text-muted);
    font-family: var(--font-ui);
    font-size: 12px;
    cursor: pointer;
    text-align: left;
    border-top: 1px dashed var(--border);
    transition: background var(--ease-fast), color var(--ease-fast);
  }

  .append-btn:hover {
    background: var(--bg-hover);
    color: var(--text-secondary);
  }

  .append-btn:focus-visible {
    outline: 2px solid var(--accent);
    outline-offset: -2px;
  }

  :global(.append-icon) {
    width: 14px;
    height: 14px;
    stroke-width: 2;
    pointer-events: none;
    opacity: 0.6;
  }

  /* ── Loading Toast ── */
  .loading-toast {
    position: fixed;
    bottom: 48px;
    right: 16px;
    display: flex;
    align-items: center;
    gap: 8px;
    background: var(--bg-elevated);
    border: 1px solid var(--border);
    padding: 8px 14px;
    border-radius: var(--radius-lg);
    box-shadow: var(--shadow-md);
    color: var(--text-secondary);
    font-family: var(--font-ui);
    font-size: 12px;
    z-index: 100;
    animation: toast-in 200ms cubic-bezier(0.4, 0, 0.2, 1);
  }

  .loading-dot {
    width: 6px;
    height: 6px;
    border-radius: 50%;
    background: var(--accent);
    animation: pulse 1s ease-in-out infinite;
  }

  @keyframes toast-in {
    from {
      opacity: 0;
      transform: translateY(8px);
    }
    to {
      opacity: 1;
      transform: translateY(0);
    }
  }

  @keyframes pulse {
    0%, 100% { opacity: 0.4; transform: scale(0.85); }
    50% { opacity: 1; transform: scale(1); }
  }

  /* ── Empty State ── */
  .empty-state {
    display: flex;
    flex-direction: column;
    align-items: center;
    justify-content: center;
    height: 100%;
    gap: 12px;
    padding: 48px;
    text-align: center;
    animation: fade-in 400ms cubic-bezier(0.4, 0, 0.2, 1);
  }

  @keyframes fade-in {
    from { opacity: 0; transform: translateY(12px); }
    to { opacity: 1; transform: translateY(0); }
  }

  .empty-glyph {
    color: var(--text-muted);
    opacity: 0.5;
    margin-bottom: 4px;
  }

  .empty-title {
    margin: 0;
    font-family: var(--font-ui);
    font-size: 16px;
    font-weight: 600;
    color: var(--text-secondary);
  }

  .empty-hint {
    margin: 0;
    font-family: var(--font-ui);
    font-size: 13px;
    color: var(--text-muted);
  }

  .empty-actions {
    display: flex;
    align-items: center;
    justify-content: center;
    margin-top: 4px;
  }

  .empty-open-btn {
    appearance: none;
    border: 1px solid var(--border-strong);
    background: linear-gradient(135deg, var(--accent) 0%, var(--accent-select) 100%);
    color: #fff;
    padding: 10px 16px;
    border-radius: var(--radius-md);
    font-family: var(--font-ui);
    font-size: 13px;
    font-weight: 600;
    cursor: pointer;
    box-shadow: var(--shadow-md);
    transition: transform var(--ease-fast), box-shadow var(--ease-fast), opacity var(--ease-fast);
  }

  .empty-open-btn:hover {
    transform: translateY(-1px);
    box-shadow: 0 10px 20px rgba(139, 92, 246, 0.18);
  }

  .empty-open-btn:active {
    transform: translateY(0);
  }

  .recent-files {
    width: min(640px, 100%);
    margin-top: 10px;
    display: flex;
    flex-direction: column;
    gap: 10px;
  }

  .recent-files-title {
    margin: 0;
    font-family: var(--font-ui);
    font-size: 11px;
    font-weight: 600;
    letter-spacing: 0.08em;
    text-transform: uppercase;
    color: var(--text-muted);
  }

  .recent-files-list {
    display: flex;
    flex-direction: column;
    gap: 8px;
  }

  .recent-file-btn {
    appearance: none;
    width: 100%;
    border: 1px solid var(--border);
    background: var(--bg-elevated);
    border-radius: var(--radius-md);
    padding: 10px 12px;
    display: flex;
    flex-direction: column;
    gap: 4px;
    text-align: left;
    cursor: pointer;
    transition: border-color var(--ease-fast), background var(--ease-fast), transform var(--ease-fast);
  }

  .recent-file-btn:hover {
    background: var(--bg-hover);
    border-color: var(--border-strong);
    transform: translateY(-1px);
  }

  .recent-file-name {
    color: var(--text-primary);
    font-family: var(--font-ui);
    font-size: 13px;
    font-weight: 600;
  }

  .recent-file-path {
    color: var(--text-muted);
    font-family: var(--font-mono);
    font-size: 11px;
    line-height: 1.4;
    word-break: break-all;
  }

  .empty-code {
    display: inline-block;
    margin-top: 4px;
    padding: 6px 14px;
    background: var(--bg-elevated);
    border: 1px solid var(--border);
    border-radius: var(--radius-md);
    font-family: var(--font-mono);
    font-size: 13px;
    color: var(--accent-strong);
    letter-spacing: 0.02em;
  }

  /* ── GoTo Row Overlay ── */
  .goto-overlay {
    position: fixed;
    inset: 0;
    z-index: 300;
    display: flex;
    justify-content: center;
    padding-top: 80px;
    background: rgba(0, 0, 0, 0.3);
    animation: fade-in 100ms ease;
  }

  .goto-box {
    background: var(--bg-elevated);
    border: 1px solid var(--border);
    border-radius: var(--radius-lg);
    box-shadow: var(--shadow-md);
    padding: 16px 20px;
    display: flex;
    flex-direction: column;
    gap: 8px;
    min-width: 220px;
    height: fit-content;
  }

  .goto-label {
    font-family: var(--font-ui);
    font-size: 12px;
    font-weight: 600;
    color: var(--text-secondary);
  }

  .goto-input {
    width: 100%;
    padding: 8px 12px;
    border: 1px solid var(--border);
    border-radius: var(--radius-md);
    background: var(--bg-surface);
    color: var(--text-primary);
    font-family: var(--font-mono);
    font-size: 14px;
    outline: none;
    transition: border-color var(--ease-fast);
  }

  .goto-input:focus {
    border-color: var(--accent);
    box-shadow: 0 0 0 2px var(--accent-glow);
  }

  .goto-input::-webkit-inner-spin-button,
  .goto-input::-webkit-outer-spin-button {
    -webkit-appearance: none;
    margin: 0;
  }

  /* ── Search Highlights ── */
  :global(.search-match) {
    background: rgba(251, 191, 36, 0.2) !important;
  }

  :global(.search-current) {
    background: rgba(251, 191, 36, 0.45) !important;
    box-shadow: inset 0 0 0 1px var(--status-warning);
  }

  @media (max-width: 640px) {
    .file-inspector {
      align-items: flex-start;
    }

    .file-inspector-meta {
      justify-content: flex-start;
    }

    .import-dialog,
    .conflict-dialog,
    .preferences-dialog {
      width: calc(100vw - 20px);
      padding: 16px;
    }

    .import-controls,
    .preferences-grid,
    .preferences-meta {
      grid-template-columns: 1fr;
    }

    .hidden-columns-bar {
      padding-inline: 10px;
      gap: 6px;
    }

    .hidden-column-chip,
    .hidden-columns-reset {
      max-width: 100%;
    }
  }

</style>
