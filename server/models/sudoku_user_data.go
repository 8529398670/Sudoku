package models

import (
	json "encoding/json"
	errors "errors"
	time "time"

	db "sudoku/server/db"
	encryption "sudoku/server/encryption"
)

// What one player keeps, for copying one account's data to another and for
// mirrors (user_data.go, mirror.go). Each of the game's buckets holds one
// record per player, keyed by user id, so the parts here read and write that
// record rather than registering a bucket of records.
//
//   - settings: copied when the target has none of its own; not mirrored, a
//     setting is how a player likes the game, not what they made in it.
//   - games: the saved games, merged by game id, the more recently played copy
//     of a game winning.
//   - results: every finished game, one per game id.
//   - features, journal, visits: not copied, with the reason registered below.
//     They are not transferred either, and need no Left: the plain account
//     delete (DeleteSudokuData) already removes all of them.
//
// settings, games and results also move with the account (transfer.go): the
// player owns each alone and nobody else uses it, so Export writes it, Import
// merges it as Copy does, and Left removes it at the source.
func init() {
	RegisterUserData( UserData{ Name: "settings" , Copy: copySudokuSettings , NotMirrored: settingsNotMirrored , Export: exportSudokuSettings , Import: importSudokuSettings , Left: leftSudokuBucket( db.BucketSudokuSettings ) } )
	RegisterUserData( UserData{ Name: "games" , Copy: copySudokuGames , Mirror: sudokuGamesMirror{} , Export: exportSudokuGames , Import: importSudokuGames , Left: leftSudokuBucket( db.BucketSudokuGames ) } )
	RegisterUserData( UserData{ Name: "results" , Copy: copySudokuResults , Mirror: sudokuResultsMirror{} , Export: exportSudokuResults , Import: importSudokuResults , Left: leftSudokuBucket( db.BucketSudokuResults ) } )
	RegisterUserDataNotCopied( "features" , "an admin's limits on this one player (hints, check, reveal), not something the player made" )
	RegisterUserDataNotCopied( "journal" , "the move-by-move record of the source's own play, read by the admin history screen for that player" )
	RegisterUserDataNotCopied( "visits" , "the source's sign-in sessions and devices" )
}

func copySudokuSettings( tx *db.Tx , from *User , to *User , ids *IDMap , options CopyOptions ) ( report PartReport , err error ) {
	theirs := &SudokuSettings{}
	err = tx.Get( db.BucketSudokuSettings , encryption.Uint64ToBytes( from.ID ) , theirs )
	if errors.Is( err , db.ErrNotFound ) { err = nil ; return }
	if err != nil { return }
	report , err = putSudokuSettings( tx , to , theirs )
	return
}

// putSudokuSettings gives to the settings when it has none of its own.
func putSudokuSettings( tx *db.Tx , to *User , theirs *SudokuSettings ) ( report PartReport , err error ) {
	mine := &SudokuSettings{}
	err = tx.Get( db.BucketSudokuSettings , encryption.Uint64ToBytes( to.ID ) , mine )
	if err == nil {
		report.Skipped++ // the target keeps its own
		return
	}
	if errors.Is( err , db.ErrNotFound ) == false { return }
	err = tx.Put( db.BucketSudokuSettings , encryption.Uint64ToBytes( to.ID ) , theirs )
	if err == nil { report.Copied++ }
	return
}

func copySudokuGames( tx *db.Tx , from *User , to *User , ids *IDMap , options CopyOptions ) ( report PartReport , err error ) {
	theirs := newSavedGames()
	if err = getOrEmpty( tx , db.BucketSudokuGames , encryption.Uint64ToBytes( from.ID ) , theirs ); err != nil { return }
	report , err = mergeSudokuGames( tx , to , theirs )
	return
}

// mergeSudokuGames merges theirs into to's saved games: a game to already
// has stays unless theirs was played more recently.
func mergeSudokuGames( tx *db.Tx , to *User , theirs *SavedGames ) ( report PartReport , err error ) {
	if len( theirs.Games ) == 0 { return }
	mine := newSavedGames()
	if err = getOrEmpty( tx , db.BucketSudokuGames , encryption.Uint64ToBytes( to.ID ) , mine ); err != nil { return }
	if mine.Games == nil { mine.Games = map[string]*SavedGame{} }
	for id , game := range theirs.Games {
		if existing := mine.Games[ id ]; existing != nil && existing.UpdatedAt >= game.UpdatedAt {
			report.Skipped++
			continue
		}
		made := *game
		mine.Games[ id ] = &made
		report.Copied++
		if mine.CurrentID == "" { mine.CurrentID = theirs.CurrentID }
	}
	if report.Copied == 0 { return }
	pruneSavedGames( mine )
	err = tx.Put( db.BucketSudokuGames , encryption.Uint64ToBytes( to.ID ) , mine )
	return
}

func copySudokuResults( tx *db.Tx , from *User , to *User , ids *IDMap , options CopyOptions ) ( report PartReport , err error ) {
	theirs := &SudokuResultLog{}
	if err = getOrEmpty( tx , db.BucketSudokuResults , encryption.Uint64ToBytes( from.ID ) , theirs ); err != nil { return }
	report , err = mergeSudokuResults( tx , to , theirs.Results )
	return
}

// mergeSudokuResults adds the results to's log does not have, by game id.
func mergeSudokuResults( tx *db.Tx , to *User , results []SudokuResult ) ( report PartReport , err error ) {
	if len( results ) == 0 { return }
	mine := &SudokuResultLog{}
	if err = getOrEmpty( tx , db.BucketSudokuResults , encryption.Uint64ToBytes( to.ID ) , mine ); err != nil { return }
	seen := make( map[string]bool , len( mine.Results ) )
	for _ , existing := range mine.Results { seen[ existing.GameID ] = true }
	for _ , result := range results {
		if seen[ result.GameID ] {
			report.Skipped++
			continue
		}
		seen[ result.GameID ] = true
		mine.Results = append( mine.Results , result )
		report.Copied++
	}
	if report.Copied == 0 { return }
	if overflow := len( mine.Results ) - SudokuMaxResults; overflow > 0 {
		mine.Results = append( []SudokuResult( nil ) , mine.Results[ overflow: ]... )
	}
	err = tx.Put( db.BucketSudokuResults , encryption.Uint64ToBytes( to.ID ) , mine )
	return
}

// sudokuGamesMirror keeps saved games in step. A game's id is its puzzle id,
// the same on every account, and updated_at (the client's milliseconds, shown
// as a time) says which side played it last.
type sudokuGamesMirror struct{}

func ( sudokuGamesMirror ) MirrorFields() ( fields MirrorFields ) {
	fields = MirrorFields{ UserField: "user_id" , NameField: "-" }
	return
}

func ( sudokuGamesMirror ) MirrorList( tx *db.Tx , user *User ) ( records map[ string ]MirrorRecord , err error ) {
	records = map[ string ]MirrorRecord{}
	saved := newSavedGames()
	if err = getOrEmpty( tx , db.BucketSudokuGames , encryption.Uint64ToBytes( user.ID ) , saved ); err != nil { return }
	for id , game := range saved.Games {
		record := MirrorRecord{}
		record[ "id" ] , _ = json.Marshal( id )
		record[ "updated_at" ] , _ = json.Marshal( time.UnixMilli( game.UpdatedAt ).UTC() )
		record[ "state" ] = game.State
		records[ id ] = record
	}
	return
}

func ( sudokuGamesMirror ) MirrorWrite( tx *db.Tx , user *User , id string , record MirrorRecord , sync *MirrorSync ) ( new_id string , stored MirrorRecord , err error ) {
	new_id = id
	if new_id == "" { new_id = recordID( record ) }
	var at time.Time
	json.Unmarshal( record[ "updated_at" ] , &at )
	saved := newSavedGames()
	if err = getOrEmpty( tx , db.BucketSudokuGames , encryption.Uint64ToBytes( user.ID ) , saved ); err != nil { return }
	if saved.Games == nil { saved.Games = map[string]*SavedGame{} }
	stored = cloneRecord( record )
	stored[ "user_id" ] , _ = json.Marshal( user.ID )
	if existing := saved.Games[ new_id ]; existing != nil && id == "" && existing.UpdatedAt > at.UnixMilli() {
		// The same puzzle already played further here: the later play wins.
		stored[ "updated_at" ] , _ = json.Marshal( time.UnixMilli( existing.UpdatedAt ).UTC() )
		stored[ "state" ] = existing.State
		return
	}
	saved.Games[ new_id ] = &SavedGame{ ID: new_id , UpdatedAt: at.UnixMilli() , State: record[ "state" ] }
	err = tx.Put( db.BucketSudokuGames , encryption.Uint64ToBytes( user.ID ) , saved )
	return
}

func ( sudokuGamesMirror ) MirrorDelete( tx *db.Tx , user *User , record MirrorRecord , sync *MirrorSync ) ( err error ) {
	id := recordID( record )
	saved := newSavedGames()
	if err = getOrEmpty( tx , db.BucketSudokuGames , encryption.Uint64ToBytes( user.ID ) , saved ); err != nil { return }
	if saved.Games[ id ] == nil { return }
	delete( saved.Games , id )
	if saved.CurrentID == id { saved.CurrentID = "" }
	err = tx.Put( db.BucketSudokuGames , encryption.Uint64ToBytes( user.ID ) , saved )
	return
}

// sudokuResultsMirror keeps finished games in step; a game has one result,
// so its game id is the record's id.
type sudokuResultsMirror struct{}

func ( sudokuResultsMirror ) MirrorFields() ( fields MirrorFields ) {
	fields = MirrorFields{ UserField: "user_id" , NameField: "-" }
	return
}

func ( sudokuResultsMirror ) MirrorList( tx *db.Tx , user *User ) ( records map[ string ]MirrorRecord , err error ) {
	records = map[ string ]MirrorRecord{}
	log := &SudokuResultLog{}
	if err = getOrEmpty( tx , db.BucketSudokuResults , encryption.Uint64ToBytes( user.ID ) , log ); err != nil { return }
	for _ , result := range log.Results {
		encoded , _ := json.Marshal( result )
		record := MirrorRecord{}
		if json.Unmarshal( encoded , &record ) != nil { continue }
		record[ "id" ] , _ = json.Marshal( result.GameID )
		records[ result.GameID ] = record
	}
	return
}

func ( sudokuResultsMirror ) MirrorWrite( tx *db.Tx , user *User , id string , record MirrorRecord , sync *MirrorSync ) ( new_id string , stored MirrorRecord , err error ) {
	new_id = id
	if new_id == "" { new_id = recordID( record ) }
	result := SudokuResult{}
	body := cloneRecord( record )
	delete( body , "id" )
	delete( body , "user_id" )
	encoded , _ := json.Marshal( body )
	if err = json.Unmarshal( encoded , &result ) ; err != nil { return }
	result.GameID = new_id
	log := &SudokuResultLog{}
	if err = getOrEmpty( tx , db.BucketSudokuResults , encryption.Uint64ToBytes( user.ID ) , log ); err != nil { return }
	replaced := false
	for index := range log.Results {
		if log.Results[ index ].GameID == new_id {
			log.Results[ index ] = result
			replaced = true
		}
	}
	if replaced == false { log.Results = append( log.Results , result ) }
	stored = cloneRecord( record )
	stored[ "user_id" ] , _ = json.Marshal( user.ID )
	err = tx.Put( db.BucketSudokuResults , encryption.Uint64ToBytes( user.ID ) , log )
	return
}

func ( sudokuResultsMirror ) MirrorDelete( tx *db.Tx , user *User , record MirrorRecord , sync *MirrorSync ) ( err error ) {
	id := recordID( record )
	log := &SudokuResultLog{}
	if err = getOrEmpty( tx , db.BucketSudokuResults , encryption.Uint64ToBytes( user.ID ) , log ); err != nil { return }
	kept := log.Results[ :0 ]
	for _ , result := range log.Results {
		if result.GameID != id { kept = append( kept , result ) }
	}
	log.Results = kept
	err = tx.Put( db.BucketSudokuResults , encryption.Uint64ToBytes( user.ID ) , log )
	return
}
