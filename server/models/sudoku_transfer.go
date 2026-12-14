package models

import (
	json "encoding/json"
	errors "errors"

	db "sudoku/server/db"
	encryption "sudoku/server/encryption"
)

// The player's own parts in a transfer or a move (transfer.go). Settings,
// games and results belong to one player alone, so they move: Export writes
// them, Import merges them as a copy does (what the account already has
// stays; a game goes by which copy was played last), and Left removes them
// at the source when the account is deleted after the move. features,
// journal and visits stay NotCopied: the plain delete already removes them.

// sudokuGameLine is one saved game in a bundle; current marks the game the
// player had open.
type sudokuGameLine struct {
	ID        string          `json:"id"`
	UpdatedAt int64           `json:"updated_at"`
	State     json.RawMessage `json:"state"`
	Current   bool            `json:"current,omitempty"`
}

func exportSudokuSettings( tx *db.Tx , user *User , out *PartWriter ) ( err error ) {
	settings := &SudokuSettings{}
	err = tx.Get( db.BucketSudokuSettings , encryption.Uint64ToBytes( user.ID ) , settings )
	if errors.Is( err , db.ErrNotFound ) { err = nil ; return }
	if err != nil { return }
	err = out.Write( settings )
	return
}

func importSudokuSettings( tx *db.Tx , user *User , in *PartReader , ids *IDMap , options CopyOptions ) ( report PartReport , err error ) {
	record := &SudokuSettings{}
	for in.Next( record ) {
		if ValidSudokuSettings( record.Values ) == false {
			err = BadBundle( "settings: not valid settings" )
			return
		}
		made := &SudokuSettings{ Values: record.Values , UpdatedAt: record.UpdatedAt }
		put , put_err := putSudokuSettings( tx , user , made )
		if put_err != nil {
			err = put_err
			return
		}
		report.Copied += put.Copied
		report.Skipped += put.Skipped
		record = &SudokuSettings{}
	}
	return
}

func exportSudokuGames( tx *db.Tx , user *User , out *PartWriter ) ( err error ) {
	saved := newSavedGames()
	if err = getOrEmpty( tx , db.BucketSudokuGames , encryption.Uint64ToBytes( user.ID ) , saved ); err != nil { return }
	for id , game := range saved.Games {
		if err = out.Write( sudokuGameLine{ ID: id , UpdatedAt: game.UpdatedAt , State: game.State , Current: id == saved.CurrentID } ); err != nil { return }
	}
	return
}

func importSudokuGames( tx *db.Tx , user *User , in *PartReader , ids *IDMap , options CopyOptions ) ( report PartReport , err error ) {
	theirs := newSavedGames()
	line := &sudokuGameLine{}
	for in.Next( line ) {
		if ValidSudokuGameID( line.ID ) == false || ValidSudokuState( line.State ) == false {
			err = BadBundle( "games: not a valid saved game" )
			return
		}
		theirs.Games[ line.ID ] = &SavedGame{ ID: line.ID , UpdatedAt: line.UpdatedAt , State: line.State }
		if line.Current { theirs.CurrentID = line.ID }
		line = &sudokuGameLine{}
	}
	if in.Err() != nil { return }
	report , err = mergeSudokuGames( tx , user , theirs )
	return
}

func exportSudokuResults( tx *db.Tx , user *User , out *PartWriter ) ( err error ) {
	log := &SudokuResultLog{}
	if err = getOrEmpty( tx , db.BucketSudokuResults , encryption.Uint64ToBytes( user.ID ) , log ); err != nil { return }
	for _ , result := range log.Results {
		if err = out.Write( result ) ; err != nil { return }
	}
	return
}

func importSudokuResults( tx *db.Tx , user *User , in *PartReader , ids *IDMap , options CopyOptions ) ( report PartReport , err error ) {
	results := []SudokuResult{}
	result := &SudokuResult{}
	for in.Next( result ) {
		if ValidSudokuResult( result ) == false {
			err = BadBundle( "results: not a valid result" )
			return
		}
		results = append( results , *result )
		result = &SudokuResult{}
	}
	if in.Err() != nil { return }
	report , err = mergeSudokuResults( tx , user , results )
	return
}

// leftSudokuBucket removes the account's one record in bucket when the
// account moved away (AUTH-89).
func leftSudokuBucket( bucket string ) ( left func( tx *db.Tx , user *User ) error ) {
	left = func( tx *db.Tx , user *User ) ( err error ) {
		err = tx.Delete( bucket , encryption.Uint64ToBytes( user.ID ) )
		return
	}
	return
}
