import { splitQuestion } from "@glimstone/core";

// A full stop needs the space after it, so a version or an address stays whole.
const SENTENCE_END = /[.!।](?=\s)|[。！？](?=.)/;

/** splitLead parts a message into the line that leads a window and what follows
 *  it: the question where one comes first, otherwise the first sentence. */
export function splitLead(message: string): { question: string; detail: string } {
  const split = splitQuestion(message);
  if (split.detail) return split;
  const at = split.question.search(SENTENCE_END);
  if (at < 0) return split;
  return { question: split.question.slice(0, at + 1), detail: split.question.slice(at + 1).trim() };
}
