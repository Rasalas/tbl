import { describe, expect, it } from 'vitest';

import { createPastePlan, formatClipboardTable, parseClipboardTable } from './clipboardTable.js';

describe('clipboardTable', () => {
  it('parses tabular clipboard text with tabs and csv', () => {
    expect(parseClipboardTable('a\tb\n1\t2')).toEqual([
      ['a', 'b'],
      ['1', '2'],
    ]);

    expect(parseClipboardTable('"Ada","Lovelace"\n"Grace","Hopper"')).toEqual([
      ['Ada', 'Lovelace'],
      ['Grace', 'Hopper'],
    ]);
  });

  it('formats copied ranges as tab-separated clipboard text', () => {
    expect(formatClipboardTable([
      ['Ada', '31'],
      ['Grace', '42'],
    ])).toBe('Ada\t31\nGrace\t42');
  });

  it('creates a batch paste plan including restored and inserted rows', () => {
    let idCounter = 3;
    const plan = createPastePlan({
      csvData: [
        ['Ada', '31'],
        ['Grace', '42'],
      ],
      rowIds: ['row-1', 'row-2'],
      newRowIds: new Set(),
      deletedRowIds: new Set(['row-2']),
      modifiedCells: new Set(),
      headers: ['name', 'age'],
      startRow: 1,
      startCol: 0,
      pastedRows: [
        ['Linus', '55'],
        ['Margaret', '85'],
      ],
      createRowId: () => `row-${idCounter++}`,
    });

    expect(plan.csvData).toEqual([
      ['Ada', '31'],
      ['Linus', '55'],
      ['Margaret', '85'],
    ]);
    expect(plan.rowIds).toEqual(['row-1', 'row-2', 'row-3']);
    expect([...plan.newRowIds]).toEqual(['row-3']);
    expect([...plan.deletedRowIds]).toEqual([]);
    expect(plan.actions).toEqual([
      { type: 'row_restore', rowId: 'row-2' },
      {
        type: 'cell_edit',
        rowId: 'row-2',
        col: 0,
        oldValue: 'Grace',
        newValue: 'Linus',
        wasModified: false,
      },
      {
        type: 'cell_edit',
        rowId: 'row-2',
        col: 1,
        oldValue: '42',
        newValue: '55',
        wasModified: false,
      },
      {
        type: 'row_insert',
        rowId: 'row-3',
        index: 2,
        data: ['Margaret', '85'],
      },
    ]);
  });
});

it('round trips a quoted multiline field, commas, quotes, tabs and empty values', () => {
  for (const rows of [[['1,25']], [['a\nb', 'A "quote"', 'x\ty'], ['1', '', '']], [['a'], ['']]]) {
    expect(parseClipboardTable(formatClipboardTable(rows))).toEqual(rows);
  }
  expect(() => parseClipboardTable('"incomplete')).toThrow();
});

it('pastes only into visible rows and columns', () => {
  const plan = createPastePlan({
    csvData: [['a', 'b', 'c'], ['1', '2', '3'], ['d', 'e', 'f']],
    rowIds: ['a', 'b', 'c'], newRowIds: new Set(), deletedRowIds: new Set(), modifiedCells: new Set(),
    headers: ['x', 'y', 'z'], startRow: 0, startCol: 0,
    pastedRows: [['A', 'C'], ['D', 'F']], visibleRows: [0, 2], visibleColumns: [0, 2],
  });
  expect(plan.csvData).toEqual([['A', 'b', 'C'], ['1', '2', '3'], ['D', 'e', 'F']]);
});
