import { HistorySubject, type HouseholdHistoryEntry } from '@fijo/api-client';
import { displayClock, displayDate, wallClock } from '$lib/time';

/** What the owner calls each field an entry can say changed. */
const FIELD_NAMES: Record<string, string> = {
  name: 'name',
  email: 'email',
  phone: 'phone',
  notes: 'notes',
  language: 'language',
  relationship: 'relationship',
  remindersOff: 'reminders on or off',
  firstReminder: 'first reminder',
  secondReminder: 'second reminder',
  contactID: 'contact',
  optedOut: 'opt-out',
  verifiedAt: 'verification',
  archivedAt: 'archive',
};

function list(words: string[]): string {
  if (words.length <= 1) return words.join('');
  return `${words.slice(0, -1).join(', ')} and ${words[words.length - 1]}`;
}

/** One line of a client's history, as the page reads it. */
export function shapeHistory(entry: HouseholdHistoryEntry, zone: string, selfId: string) {
  const at = wallClock(entry.occurredAt ?? new Date(0), zone);
  const fields = list(entry.changedFields.map((f) => FIELD_NAMES[f] ?? f));
  const who = entry.subjectName;
  const role = entry.subject === HistorySubject.HISTORY_SUBJECT_CONTACT ? 'contact' : 'student';

  let what: string;
  if (entry.subject === HistorySubject.HISTORY_SUBJECT_HOUSEHOLD) {
    what = { created: 'Added the client', archived: 'Archived the client' }[entry.eventType] ?? `Changed the ${fields}`;
  } else {
    what =
      {
        created: `Added ${who} as a ${role}`,
        archived: `Removed ${who} as a ${role}`,
      }[entry.eventType] ?? `Changed ${who}'s ${fields}`;
  }

  return {
    id: entry.id,
    what,
    when: `${displayDate(at.date)}, ${displayClock(at.minute)}`,
    by: entry.actorUserId === '' ? 'Fijo' : entry.actorUserId === selfId ? 'You' : 'Someone else in your studio',
  };
}

export type ShapedHistory = ReturnType<typeof shapeHistory>;
