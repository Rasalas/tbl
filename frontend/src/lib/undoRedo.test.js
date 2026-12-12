import { describe, expect, it } from 'vitest';

import { createUndoRedoStack } from './undoRedo.js';

describe('createUndoRedoStack', () => {
  it('tracks undo/redo counts and clears redo on push', () => {
    const stack = createUndoRedoStack(3);

    stack.push({ type: 'a' });
    stack.push({ type: 'b' });

    expect(stack.undoCount()).toBe(2);
    expect(stack.redoCount()).toBe(0);

    const undone = stack.popUndo();
    stack.pushRedo(undone);

    expect(stack.undoCount()).toBe(1);
    expect(stack.redoCount()).toBe(1);

    stack.push({ type: 'c' });

    expect(stack.undoCount()).toBe(2);
    expect(stack.redoCount()).toBe(0);
  });

  it('respects max size by dropping oldest undo entries', () => {
    const stack = createUndoRedoStack(2);

    stack.push({ type: 'a' });
    stack.push({ type: 'b' });
    stack.push({ type: 'c' });

    expect(stack.undoCount()).toBe(2);
    expect(stack.popUndo()).toEqual({ type: 'c' });
    expect(stack.popUndo()).toEqual({ type: 'b' });
    expect(stack.popUndo()).toBeNull();
  });
});

it('remembers unsaved changes older than the undo limit', () => {
  const stack = createUndoRedoStack(1);
  stack.push({ type: 'a' });
  stack.push({ type: 'b' });
  stack.popUndo();
  expect(stack.hasChanges()).toBe(true);
  stack.clear();
  expect(stack.hasChanges()).toBe(false);
});
