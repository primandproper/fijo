import { describe, expect, it } from 'vitest';
import { HistorySubject, type HouseholdHistoryEntry } from '@fijo/api-client';
import { shapeHistory } from './history';

function entry(over: Partial<HouseholdHistoryEntry>): HouseholdHistoryEntry {
  return {
    id: 'e1',
    occurredAt: new Date('2026-11-10T22:30:00Z'),
    actorUserId: 'me',
    subject: HistorySubject.HISTORY_SUBJECT_HOUSEHOLD,
    subjectId: 'h1',
    subjectName: '',
    eventType: 'created',
    changedFields: [],
    ...over,
  };
}

describe('shapeHistory', () => {
  it('says what happened to the client', () => {
    expect(shapeHistory(entry({}), 'America/Chicago', 'me').what).toBe('Added the client');
    expect(shapeHistory(entry({ eventType: 'archived' }), 'America/Chicago', 'me').what).toBe('Archived the client');
  });

  it('names the person, and what about them changed', () => {
    const changed = shapeHistory(
      entry({
        subject: HistorySubject.HISTORY_SUBJECT_CONTACT,
        subjectName: 'Lucía García',
        eventType: 'updated',
        changedFields: ['email', 'language', 'remindersOff'],
      }),
      'America/Chicago',
      'me',
    );
    expect(changed.what).toBe("Changed Lucía García's email, language and reminders on or off");

    const added = shapeHistory(
      entry({ subject: HistorySubject.HISTORY_SUBJECT_ATTENDEE, subjectName: 'Sofía García' }),
      'America/Chicago',
      'me',
    );
    expect(added.what).toBe('Added Sofía García as a student');
  });

  it('says who, in the owner’s words', () => {
    expect(shapeHistory(entry({}), 'America/Chicago', 'me').by).toBe('You');
    expect(shapeHistory(entry({ actorUserId: 'them' }), 'America/Chicago', 'me').by).toBe(
      'Someone else in your studio',
    );
    expect(shapeHistory(entry({ actorUserId: '' }), 'America/Chicago', 'me').by).toBe('Fijo');
  });

  it('says when in the zone it is shown in', () => {
    expect(shapeHistory(entry({}), 'America/Chicago', 'me').when).toContain('4:30');
  });
});
