package domain

import (
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

func TestHoursOpenAndWeekly(t *testing.T) {
	loc, err := time.LoadLocation("America/Asuncion")
	require.NoError(t, err)
	days := make([]Day, 7)
	for i := range days {
		days[i] = Day{Mode: DayClosed}
	}
	days[1] = Day{Mode: DayRange, Opens: "09:00", Closes: "18:00"} // Monday
	days[6] = Day{Mode: DayAllDay}                                 // Saturday
	h := Hours{Zone: loc, Days: days}
	monday := time.Date(2027, 1, 4, 10, 0, 0, 0, loc)
	require.True(t, h.Open(monday))
	require.False(t, h.Open(monday.Add(9*time.Hour)))
	require.False(t, h.Open(monday.AddDate(0, 0, 1)))
	require.True(t, h.Open(time.Date(2027, 1, 9, 23, 0, 0, 0, loc)))
	require.Equal(t, []Weekly{{"MONDAY", "0900", "1800"}, {"SATURDAY", "0000", "2359"}}, h.Weekly())
	require.True(t, Hours{}.Open(monday))
	require.Nil(t, Hours{}.Weekly())
}

func TestSettingsNormalize(t *testing.T) {
	s, err := Settings{MissedMessage: "  Perdón, no pudimos atenderte.  "}.Normalize()
	require.NoError(t, err)
	require.Equal(t, "Perdón, no pudimos atenderte.", s.MissedMessage)
	_, err = Settings{Transcribe: true}.Normalize()
	var ve *ValidationError
	require.ErrorAs(t, err, &ve)
	require.Equal(t, "needs_record", ve.Fields[0].Code)
}

func TestEndedAndReasons(t *testing.T) {
	at := time.Date(2027, 1, 4, 10, 0, 0, 0, time.UTC)
	answered := at.Add(-75 * time.Second)
	e := Ended(Call{AnsweredAt: &answered}, at, 0)
	require.Equal(t, StatusCompleted, e.Status)
	require.Equal(t, 75, *e.Duration)
	require.Equal(t, 60, *Ended(Call{AnsweredAt: &answered}, at, 60).Duration)
	require.True(t, ReasonNobodyAvailable.SendsMissedMessage())
	require.False(t, ReasonCallsOff.SendsMissedMessage())
	require.True(t, ValidSDP("v=0\r\no=- 1 1 IN IP4 0.0.0.0\r\n"))
	require.False(t, ValidSDP("hola"))
	require.True(t, StatusRinging.Live())
	require.False(t, StatusMissed.Live())
}
