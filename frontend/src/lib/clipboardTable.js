// Clipboard text may contain quoted tabs, newlines and escaped quotes.
// Only use commas as separators when the first record has no unquoted tabs.
function detectDelimiter(text) {
  let quoted = false;
  let comma = false;
  for (let i = 0; i < text.length; i++) {
    if (text[i] === '"') quoted = !quoted;
    if (quoted) continue;
    if (text[i] === '\t') return '\t';
    if (text[i] === '\n') break;
    if (text[i] === ',') comma = true;
  }
  return comma ? ',' : '\t';
}

export function parseClipboardTable(text) {
  const input = String(text ?? '').replace(/\r\n?/g, '\n');
  if (!input) return [];
  const delimiter = detectDelimiter(input);
  const rows = [];
  let row = [];
  let field = '';
  let quoted = false;
  for (let i = 0; i < input.length; i++) {
    const ch = input[i];
    if (ch === '"' && (quoted || field === '')) {
      if (quoted && input[i + 1] === '"') {
        field += '"';
        i++;
      } else {
        quoted = !quoted;
      }
    } else if (!quoted && (ch === delimiter || ch === '\n')) {
      row.push(field);
      field = '';
      if (ch === '\n') {
        rows.push(row);
        row = [];
      }
    } else {
      field += ch;
    }
  }
  if (quoted) throw new Error('Nicht geschlossenes Anführungszeichen in der Zwischenablage.');
  if (row.length || !input.endsWith('\n')) rows.push([...row, field]);
  return rows;
}

function formatDelimitedCell(value) {
  const text = String(value ?? '');
  return /[,"\t\n\r]/.test(text) ? `"${text.replace(/"/g, '""')}"` : text;
}

export function formatClipboardTable(rows) {
  return rows.map((row) => row.length === 1 && row[0] === '' ? '""' : row.map(formatDelimitedCell).join('\t')).join('\n');
}

export function createPastePlan({
  csvData,
  rowIds,
  newRowIds,
  deletedRowIds,
  modifiedCells,
  headers,
  startRow,
  startCol,
  pastedRows,
  visibleRows,
  visibleColumns,
  createRowId,
}) {
  const clippedRows = (pastedRows ?? []).filter((row) => Array.isArray(row) && row.length > 0);
  if (clippedRows.length === 0) {
    return null;
  }

  const columns = (visibleColumns ?? headers.map((_, i) => i)).filter((col) => col >= startCol);
  const targets = visibleRows?.filter((row) => row >= startRow);
  const columnLimit = columns.length;
  if (columnLimit === 0) {
    return null;
  }

  const nextCsvData = [...csvData];
  const nextRowIds = [...rowIds];
  const nextNewRowIds = new Set(newRowIds);
  const nextDeletedRowIds = new Set(deletedRowIds);
  const nextModifiedCells = new Set(modifiedCells);
  const actions = [];
  let lastRow = startRow;
  let lastCol = startCol;
  let changedCells = 0;

  for (let rowOffset = 0; rowOffset < clippedRows.length; rowOffset += 1) {
    const sourceRow = clippedRows[rowOffset].slice(0, columnLimit);
    if (sourceRow.length === 0) continue;

    const targetRow = targets ? (targets[rowOffset] ?? nextCsvData.length) : startRow + rowOffset;
    let insertedAction = null;

    while (targetRow >= nextCsvData.length) {
      const rowId = createRowId();
      const rowIndex = nextCsvData.length;
      const emptyRow = Array.from({ length: headers.length }, () => '');
      nextCsvData.push(emptyRow);
      nextRowIds.push(rowId);
      nextNewRowIds.add(rowId);
      insertedAction = { type: 'row_insert', rowId, index: rowIndex, data: [...emptyRow] };
      actions.push(insertedAction);
    }

    const rowId = nextRowIds[targetRow];
    if (!rowId) continue;

    if (nextDeletedRowIds.has(rowId)) {
      nextDeletedRowIds.delete(rowId);
      actions.push({ type: 'row_restore', rowId });
    }

    const row = [...(nextCsvData[targetRow] ?? Array.from({ length: headers.length }, () => ''))];

    for (let colOffset = 0; colOffset < sourceRow.length; colOffset += 1) {
      const targetCol = columns[colOffset];
      if (targetCol >= headers.length) break;

      const oldValue = row[targetCol] ?? '';
      const newValue = sourceRow[colOffset] ?? '';
      if (oldValue === newValue) {
        lastRow = targetRow;
        lastCol = targetCol;
        continue;
      }

      row[targetCol] = newValue;
      changedCells += 1;
      lastRow = targetRow;
      lastCol = targetCol;

      if (nextNewRowIds.has(rowId) && insertedAction) {
        insertedAction.data = [...row];
      } else {
        actions.push({
          type: 'cell_edit',
          rowId,
          col: targetCol,
          oldValue,
          newValue,
          wasModified: modifiedCells.has(`${rowId},${targetCol}`),
        });
        nextModifiedCells.add(`${rowId},${targetCol}`);
      }
    }

    nextCsvData[targetRow] = row;
  }

  if (actions.length === 0) {
    return null;
  }

  return {
    csvData: nextCsvData,
    rowIds: nextRowIds,
    newRowIds: nextNewRowIds,
    deletedRowIds: nextDeletedRowIds,
    modifiedCells: nextModifiedCells,
    actions,
    changedCells,
    endRow: lastRow,
    endCol: lastCol,
  };
}
