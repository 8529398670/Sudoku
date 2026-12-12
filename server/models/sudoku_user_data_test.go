package models

import (
	json "encoding/json"
	testing "testing"
)

func TestCopyUserDataCopiesGamesAndResults( t *testing.T ) {
	store := testStore( t )
	from , err := CreateUser( store , "Alice" , RoleUser )
	if err != nil { t.Fatal( err ) }
	to , err := CreateUser( store , "Bob" , RoleUser )
	if err != nil { t.Fatal( err ) }
	state := json.RawMessage( `{"id":"d-1"}` )
	SaveGame( store , from.ID , &SavedGame{ ID: "d-1" , UpdatedAt: 2000 , State: state } , true )
	SaveGame( store , to.ID , &SavedGame{ ID: "d-1" , UpdatedAt: 1000 , State: json.RawMessage( `{"id":"old"}` ) } , true )
	SaveGame( store , from.ID , &SavedGame{ ID: "d-2" , UpdatedAt: 500 , State: state } , false )
	result := SudokuResult{ GameID: "d-2026-01-01-easy" , Kind: "daily" , Difficulty: "easy" , Date: "2026-01-01" , Outcome: "solved" , Seconds: 60 , FinishedAt: 1_700_000_000_000 }
	if _ , err = AddSudokuResults( store , from.ID , []SudokuResult{ result } ); err != nil { t.Fatal( err ) }

	report , err := CopyUserData( store , to.ID , from.ID , 0 , CopyOptions{} )
	if err != nil { t.Fatal( err ) }
	counts := map[ string ]PartReport{}
	for _ , part := range report.Parts { counts[ part.Name ] = part }
	if counts[ "games" ].Copied != 2 || counts[ "results" ].Copied != 1 {
		t.Fatalf( "unexpected counts: %+v" , counts )
	}
	games , _ := GetSavedGames( store , to.ID )
	if len( games.Games ) != 2 || games.Games[ "d-1" ].UpdatedAt != 2000 { t.Fatalf( "games not merged: %+v" , games.Games ) }
	results , _ := GetSudokuResults( store , to.ID )
	if len( results ) != 1 { t.Fatalf( "results not copied: %+v" , results ) }
	// a second copy changes nothing
	report , err = CopyUserData( store , to.ID , from.ID , 0 , CopyOptions{} )
	if err != nil { t.Fatal( err ) }
	for _ , part := range report.Parts {
		if ( part.Name == "games" || part.Name == "results" ) && part.Copied != 0 { t.Fatalf( "%s copied again: %+v" , part.Name , part ) }
	}
	listed := map[ string ]bool{}
	for _ , part := range report.NotCopied { listed[ part.Name ] = true }
	for _ , name := range []string{ "features" , "journal" , "visits" } {
		if listed[ name ] == false { t.Fatalf( "%s not listed as not copied" , name ) }
	}
}

func TestMirrorFollowsGamesAndResults( t *testing.T ) {
	store := testStore( t )
	from , _ := CreateUser( store , "Alice" , RoleUser )
	to , _ := CreateUser( store , "Bob" , RoleUser )
	SaveGame( store , from.ID , &SavedGame{ ID: "d-1" , UpdatedAt: 1000 , State: json.RawMessage( `{"v":1}` ) } , true )
	mirror , err := CreateMirror( store , from.ID , to.ID , true , "" , 0 )
	if err != nil { t.Fatal( err ) }
	if _ , err = SyncMirror( store , mirror.ID ); err != nil { t.Fatal( err ) }
	games , _ := GetSavedGames( store , to.ID )
	if games.Games[ "d-1" ] == nil { t.Fatal( "game did not follow" ) }

	SaveGame( store , to.ID , &SavedGame{ ID: "d-1" , UpdatedAt: 3000 , State: json.RawMessage( `{"v":2}` ) } , false )
	if _ , err = SyncMirror( store , mirror.ID ); err != nil { t.Fatal( err ) }
	games , _ = GetSavedGames( store , from.ID )
	if games.Games[ "d-1" ].UpdatedAt != 3000 { t.Fatalf( "later play did not win: %+v" , games.Games[ "d-1" ] ) }

	result := SudokuResult{ GameID: "d-2026-01-01-easy" , Kind: "daily" , Difficulty: "easy" , Date: "2026-01-01" , Outcome: "solved" , Seconds: 60 , FinishedAt: 1_700_000_000_000 }
	AddSudokuResults( store , to.ID , []SudokuResult{ result } )
	if _ , err = SyncMirror( store , mirror.ID ); err != nil { t.Fatal( err ) }
	results , _ := GetSudokuResults( store , from.ID )
	if len( results ) != 1 || results[ 0 ].Seconds != 60 { t.Fatalf( "result did not follow: %+v" , results ) }
}
