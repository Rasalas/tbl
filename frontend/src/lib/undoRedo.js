/**
 * Undo/Redo stack for TBL.
 *
 * Action types:
 *   cell_edit      { rowId, col, oldValue, newValue }
 *   row_insert     { rowId, index, data }
 *   row_delete     { rowId, index, data }          (soft-delete of existing row)
 *   row_restore    { rowId }                        (undo of soft-delete)
 *   row_remove     { rowId, index, data }           (hard-remove of unsaved row)
 *   column_insert  { colIndex, header }
 *   column_delete  { colIndex, header, cells }      cells = column data for every row
 *   sort           { previousOrder }                previousOrder = array of rowIds
 */
export function createUndoRedoStack(maxSize = 200) {
  let undoStack = [];
  let redoStack = [];
  let truncated = false;

  function push(action) {
    undoStack.push(action);
    if (undoStack.length > maxSize) {
      undoStack.shift();
      truncated = true;
    }
    redoStack = [];
  }

  function popUndo() {
    return undoStack.pop() ?? null;
  }

  function popRedo() {
    return redoStack.pop() ?? null;
  }

  function pushRedo(action) {
    redoStack.push(action);
  }

  function pushUndo(action) {
    undoStack.push(action);
  }

  function clear() {
    truncated = false;
    undoStack = [];
    redoStack = [];
  }

  function undoCount() {
    return undoStack.length;
  }

  function redoCount() {
    return redoStack.length;
  }

  function hasChanges() {
    return truncated || undoStack.length > 0;
  }

  return { hasChanges, push, popUndo, popRedo, pushRedo, pushUndo, clear, undoCount, redoCount };
}
