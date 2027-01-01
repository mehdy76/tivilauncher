package main

import "tivilauncher/internal/stats"

// Stats tells what the PC is doing. The page asks every second while the panel is
// open; a few seconds after the last time, everything is released.
func (l *Launcher) Stats() *StatsView {
	if !l.showsStats() {
		return nil
	}
	return &StatsView{l.stats.Sample(), l.screenTime.View()}
}

// EndProgram stops the processes of one program of the list, and answers with one
// of the words of stats.End. internal/stats refuses those of Windows, of
// TiviLauncher and of administrators.
func (l *Launcher) EndProgram(processes []stats.ProcessID) string {
	if !l.showsStats() {
		return stats.Refused
	}
	answer := stats.End(processes)
	l.log.Info("program ended from the statistics", "processes", len(processes), "answer", answer)
	return answer
}

func (l *Launcher) showsStats() bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.screen == screenStats
}
