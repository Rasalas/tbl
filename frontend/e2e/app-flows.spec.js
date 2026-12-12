import { expect, test } from '@playwright/test';
import { createDocument, mountApp } from './support/mockWails.js';

function dataCell(page, rowIndex, colIndex) {
  return page.locator(`tr[data-row-index="${rowIndex}"] td`).nth(colIndex + 1);
}

async function editCell(page, rowIndex, colIndex, nextValue) {
  const cell = dataCell(page, rowIndex, colIndex);
  await cell.dblclick();
  const input = cell.locator('input');
  await input.fill(nextValue);
  await input.evaluate((element) => element.blur());
  await page.waitForTimeout(50);
}

test('opens a CSV file through the import preview flow', async ({ page }) => {
  await mountApp(page, {
    document: null,
    nextSelectedPath: '/tmp/imported.csv',
    openableFiles: {
      '/tmp/imported.csv': createDocument({
        path: '/tmp/imported.csv',
        tableData: [
          ['Name', 'City'],
          ['Ada', 'Berlin'],
          ['Grace', 'London'],
        ],
      }),
    },
  });

  await page.locator('.floating-pill').getByRole('button', { name: 'Datei öffnen' }).click();
  await expect(page.getByRole('dialog', { name: 'Importvorschau' })).toBeVisible();
  await page.getByRole('button', { name: 'Importieren' }).click();

  await expect(page.locator('.file-inspector-name')).toHaveText('imported.csv');
  await expect(dataCell(page, 0, 0)).toContainText('Ada');
});

test('saves edited cells and keeps the updated content after reload', async ({ page }) => {
  await mountApp(page, {
    document: createDocument({
      path: '/tmp/mock.csv',
      tableData: [
        ['Name', 'City'],
        ['Ada', 'Berlin'],
        ['Linus', 'Helsinki'],
      ],
    }),
  });

  await editCell(page, 0, 1, 'Munich');
  await page.locator('.floating-pill').getByRole('button', { name: 'Speichern', exact: true }).click();

  await expect(dataCell(page, 0, 1)).toContainText('Munich');
  await expect(page.locator('.status-msg')).toContainText('Datei erfolgreich gespeichert');
  await expect.poll(() => page.evaluate(() => window.__mockState.saveCalls)).toBe(1);
});

test('save as updates the current file metadata', async ({ page }) => {
  await mountApp(page, {
    document: createDocument({
      path: '/tmp/mock.csv',
      tableData: [
        ['Name', 'City'],
        ['Ada', 'Berlin'],
      ],
    }),
    nextSaveAsPath: '/tmp/mock-copy.csv',
  });

  await editCell(page, 0, 0, 'Ada Lovelace');
  await page.getByRole('button', { name: 'Speichern unter' }).click();

  await expect(page.locator('.file-inspector-name')).toHaveText('mock-copy.csv');
  await expect(page.locator('.file-inspector-path')).toContainText('/tmp/mock-copy.csv');
  await expect.poll(() => page.evaluate(() => window.__mockState.saveAsCalls)).toBe(1);
});

test('reload asks for discard confirmation and restores backend data', async ({ page }) => {
  await mountApp(page, {
    document: createDocument({
      path: '/tmp/mock.csv',
      tableData: [
        ['Name', 'City'],
        ['Ada', 'Berlin'],
      ],
    }),
    confirmDiscardChanges: true,
  });

  await editCell(page, 0, 1, 'Hamburg');
  await expect(dataCell(page, 0, 1)).toContainText('Hamburg');

  await page.getByRole('button', { name: 'Neu laden' }).click();

  await expect(dataCell(page, 0, 1)).toContainText('Berlin');
  await expect.poll(() => page.evaluate(() => window.__mockState.confirmDiscardCalls)).toBe(1);
});

test('search and replace updates matching cells in the grid', async ({ page }) => {
  await mountApp(page, {
    document: createDocument({
      path: '/tmp/mock.csv',
      tableData: [
        ['Name', 'City'],
        ['Ada', 'Berlin'],
        ['Grace', 'Berlin'],
      ],
    }),
  });

  await page.getByRole('button', { name: 'Suchen' }).click();
  await page.getByPlaceholder('Suchen …').fill('Berlin');
  await page.getByRole('button', { name: 'Ersetzen umschalten' }).click();
  await page.getByPlaceholder('Ersetzen …').fill('Hamburg');
  await page.getByRole('button', { name: 'Alle' }).click();

  await expect(dataCell(page, 0, 1)).toContainText('Hamburg');
  await expect(dataCell(page, 1, 1)).toContainText('Hamburg');
});

test('switches between XLSX sheets and refreshes visible data', async ({ page }) => {
  await mountApp(page, {
    workbook: {
      current: 'Sheet1',
      sheets: {
        Sheet1: createDocument({
          path: '/tmp/workbook.xlsx',
          format: 'xlsx',
          activeSheet: 'Sheet1',
          tableData: [
            ['Name', 'Amount'],
            ['Ada', '10'],
          ],
        }),
        Sheet2: createDocument({
          path: '/tmp/workbook.xlsx',
          format: 'xlsx',
          activeSheet: 'Sheet2',
          tableData: [
            ['Name', 'Amount'],
            ['Linus', '25'],
          ],
        }),
      },
    },
  });

  await expect(page.getByRole('button', { name: 'Sheet1' })).toBeVisible();
  await page.getByRole('button', { name: 'Sheet2' }).click();

  await expect(dataCell(page, 0, 0)).toContainText('Linus');
  await expect(page.locator('.status-meta', { hasText: 'Sheet: Sheet2' })).toBeVisible();
});

async function headerAction(page, index, name) {
  await page.locator('thead th').nth(index + 1).click({ button: 'right' });
  await page.getByRole('menuitem', { name, exact: true }).click();
}

const toolbar = (page, name) => page.locator('.floating-pill').getByRole('button', { name, exact: true });

test('spaces, Enter, Escape, undo and redo keep the correct edit and dirty state', async ({ page }) => {
  await mountApp(page);
  const cell = dataCell(page, 0, 0);
  await cell.dblclick();
  await page.keyboard.type('Ada Lovelace');
  await expect.poll(() => page.evaluate(() => window.__mockState.hasUnsavedChanges)).toBe(true);
  await page.keyboard.press('Enter');
  await expect(cell.locator('input')).toHaveCount(0);
  await expect(cell).toHaveText('Ada Lovelace');
  await cell.dblclick();
  await cell.locator('input').fill('discard');
  await page.keyboard.press('Escape');
  await expect(cell).toHaveText('Ada Lovelace');
  await expect(cell).toHaveClass(/modified-cell/);
  await toolbar(page, 'Rückgängig').click();
  await expect(cell).toHaveText('Ada');
  await expect.poll(() => page.evaluate(() => window.__mockState.hasUnsavedChanges)).toBe(false);
  await toolbar(page, 'Wiederherstellen').click();
  await expect(cell).toHaveText('Ada Lovelace');
});

test('column edits and sorting keep the original JSON cell identities', async ({ page }) => {
  await mountApp(page, { document: createDocument({ path: '/tmp/data.json' }) });
  await page.locator('thead th').nth(1).dblclick();
  await page.locator('.header-edit-input').fill('Person');
  await page.keyboard.press('Enter');
  await expect.poll(() => page.evaluate(() => window.__mockState.hasUnsavedChanges)).toBe(true);
  await headerAction(page, 0, 'Absteigend sortieren');
  await expect(dataCell(page, 0, 0)).toHaveText('Linus');
  await toolbar(page, 'Rückgängig').click();
  await expect(dataCell(page, 0, 0)).toHaveText('Ada');
  await toolbar(page, 'Wiederherstellen').click();
  await expect(dataCell(page, 0, 0)).toHaveText('Linus');
  await headerAction(page, 0, 'Spalte rechts einfügen');
  await headerAction(page, 0, 'Spalte löschen');
  await toolbar(page, 'Rückgängig').click();
  await toolbar(page, 'Speichern').click();
  await expect.poll(() => page.evaluate(() => window.__mockState.saveCalls)).toBe(1);
  const payload = await page.evaluate(() => window.__mockState.savePayloads[0]);
  expect(payload.columnOrigins).toEqual([0, -1, 1]);
  expect(payload.rowOrigins).toEqual([1, 0]);
  expect(payload.data[0]).toEqual(['Person', 'Spalte2', 'City']);
});

test('filter, clipboard and search respect hidden cells', async ({ page }) => {
  await mountApp(page, { document: createDocument({
    tableData: [['Name', 'Secret', 'City'], ['A', 'x', 'Berlin'], ['B', 'y', 'Paris'], ['C', 'z', 'Berlin']],
  }) });
  await headerAction(page, 2, 'Filter …');
  await page.getByPlaceholder('Filterwert').fill('Berlin');
  await page.getByRole('button', { name: 'Anwenden' }).click();
  await expect(page.locator('.status-meta').first()).toHaveText('2 / 3 Zeilen');
  await expect(dataCell(page, 1, 0)).toHaveCount(0);
  await headerAction(page, 1, 'Spalte ausblenden');
  await dataCell(page, 0, 0).click();
  await dataCell(page, 2, 1).click({ modifiers: ['Shift'] });
  await page.keyboard.press('Control+c');
  await expect.poll(() => page.evaluate(() => window.__mockState.clipboardText)).toBe('A\tBerlin\nC\tBerlin');
  await dataCell(page, 0, 0).click();
  await page.evaluate(() => { window.__mockState.clipboardText = 'A1\nC1'; });
  await page.keyboard.press('Control+v');
  await expect(dataCell(page, 2, 0)).toHaveText('C1');
  await toolbar(page, 'Suchen').click();
  await page.getByPlaceholder('Suchen …').fill('Paris');
  await expect(page.locator('.search-count')).toHaveText('0/0');
  await page.keyboard.press('Escape');
  await headerAction(page, 1, 'Filter entfernen');
  await expect(dataCell(page, 1, 0)).toHaveText('B');
  await toolbar(page, 'Speichern').click();
  await expect.poll(() => page.evaluate(() => window.__mockState.savePayloads[0]?.data.slice(1))).toEqual([
    ['A1', 'x', 'Berlin'], ['B', 'y', 'Paris'], ['C1', 'z', 'Berlin'],
  ]);
});

test('read-only input permits saving a separate copy', async ({ page }) => {
  await mountApp(page, { document: createDocument({ readOnly: true }) });
  await expect(toolbar(page, 'Speichern')).toBeDisabled();
  await toolbar(page, 'Speichern unter').click();
  await expect(page.locator('.file-inspector-name')).toHaveText('mock-copy.csv');
  await expect(toolbar(page, 'Speichern')).toBeEnabled();
});

test('a late page from an earlier file cannot modify a newly opened document', async ({ page }) => {
  const tableData = [['Name'], ...Array.from({ length: 600 }, (_, i) => [`row ${i}`])];
  await mountApp(page, {
    document: createDocument({ tableData }),
    openableFiles: { '/tmp/other.json': createDocument({ path: '/tmp/other.json', tableData: [['New'], ['other']] }) },
  });
  await expect(dataCell(page, 0, 0)).toHaveText('row 0');
  await page.evaluate(() => {
    const app = window.go.main.App;
    const getPage = app.GetCSVDataPage;
    app.GetCSVDataPage = async (start, length) => {
      const result = await getPage(start, length);
      if (start === 250) await new Promise((resolve) => { window.releasePage = resolve; });
      return result;
    };
    document.querySelector('.table-container').scrollTop = 241 * 29;
  });
  await expect.poll(() => page.evaluate(() => !!window.releasePage)).toBe(true);
  await page.evaluate(() => window.__dropFile('/tmp/other.json'));
  await expect(dataCell(page, 0, 0)).toHaveText('other');
  await page.evaluate(() => window.releasePage());
  await expect(page.locator('.status-meta').first()).toHaveText('1 Zeilen');
  await toolbar(page, 'Speichern').click();
  await expect.poll(() => page.evaluate(() => window.__mockState.savePayloads[0]?.data)).toEqual([['New'], ['other']]);
});

test('save loads all pages and never overwrites edits after inserting a row', async ({ page }) => {
  const rows = Array.from({ length: 505 }, (_, i) => [`row ${i}`]);
  await mountApp(page, { document: createDocument({ tableData: [['Name'], ...rows] }) });
  await editCell(page, 0, 0, 'new value');
  await toolbar(page, 'Zeile hinzufügen').click();
  await expect(dataCell(page, 1, 0)).toHaveText('');
  await toolbar(page, 'Speichern').click();
  await expect.poll(() => page.evaluate(() => window.__mockState.saveCalls)).toBe(1);
  const data = await page.evaluate(() => window.__mockState.savePayloads[0].data);
  expect(data).toEqual([['Name'], ['new value'], [''], ...rows.slice(1)]);
});

test('cancelling a load during the last page does not save partial data', async ({ page }) => {
  const rows = Array.from({ length: 270 }, (_, i) => [`row ${i}`]);
  await mountApp(page, { document: createDocument({ tableData: [['Name'], ...rows] }) });
  await editCell(page, 0, 0, 'keep this');
  await page.evaluate(() => {
    const app = window.go.main.App;
    const getPage = app.GetCSVDataPage;
    app.GetCSVDataPage = async (start, length) => {
      if (start === 250) await new Promise((resolve) => { window.releasePage = resolve; });
      return getPage(start, length);
    };
  });
  await toolbar(page, 'Speichern').click();
  await page.getByRole('button', { name: 'Abbrechen' }).click();
  await page.evaluate(() => window.releasePage());
  await expect(page.locator('.status-msg')).toContainText('abgebrochen');
  expect(await page.evaluate(() => window.__mockState.saveCalls)).toBe(0);
  await expect(dataCell(page, 0, 0)).toHaveText('keep this');
});

test('cancelling a conflict keeps edits and allows saving a copy', async ({ page }) => {
  await mountApp(page, { externalConflict: { changed: true, message: 'Datei extern geändert' } });
  await editCell(page, 0, 0, 'Local');
  await toolbar(page, 'Speichern').click();
  const dialog = page.getByRole('dialog', { name: 'Speicherkonflikt' });
  await dialog.getByRole('button', { name: 'Abbrechen' }).click();
  await expect(dataCell(page, 0, 0)).toHaveText('Local');
  await toolbar(page, 'Speichern').click();
  await dialog.getByRole('button', { name: 'Speichern unter' }).click();
  await expect(page.locator('.file-inspector-name')).toHaveText('mock-copy.csv');
  expect(await page.evaluate(() => window.__mockState.saveCalls)).toBe(0);
  expect(await page.evaluate(() => window.__mockState.savePayloads[0].data[1][0])).toBe('Local');
});
