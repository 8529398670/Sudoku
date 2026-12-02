package models

import (
	errors "errors"

	db "sudoku/server/db"
	encryption "sudoku/server/encryption"
)

// SudokuFeatures are the game features an admin has switched off for one
// player. Stored as "off" so a player with no record has everything on. Its
// own bucket rather than fields on User, so the template's account record
// stays the template's.
type SudokuFeatures struct {
	HintsOff         bool `json:"hints_off,omitempty"`
	AutoCandidateOff bool `json:"auto_candidate_off,omitempty"`
	CheckOff         bool `json:"check_off,omitempty"`
	RevealOff        bool `json:"reveal_off,omitempty"`
}

// SudokuFeatureSet is the game's view of what a player may use. A
// switched-off feature is not greyed out on the Play screen -- it is not drawn.
type SudokuFeatureSet struct {
	Hints         bool `json:"hints"`
	AutoCandidate bool `json:"auto_candidate"`
	Check         bool `json:"check"`
	Reveal        bool `json:"reveal"`
}

// SudokuFeatureChange names the features to switch on or off; a nil leaves
// that feature as it is.
type SudokuFeatureChange struct {
	Hints         *bool `json:"hints,omitempty" jsonschema_description:"Hints on the Play and Training screens."`
	AutoCandidate *bool `json:"auto_candidate,omitempty" jsonschema_description:"Auto Candidate, which fills in every cell's candidates."`
	Check         *bool `json:"check,omitempty" jsonschema_description:"Check cell and Check puzzle."`
	Reveal        *bool `json:"reveal,omitempty" jsonschema_description:"Reveal cell and Reveal puzzle."`
}

func ( change *SudokuFeatureChange ) Empty() ( result bool ) {
	result = change.Hints == nil && change.AutoCandidate == nil && change.Check == nil && change.Reveal == nil
	return
}

func ( features *SudokuFeatures ) Set() ( set SudokuFeatureSet ) {
	set = SudokuFeatureSet{
		Hints:         features.HintsOff == false,
		AutoCandidate: features.AutoCandidateOff == false,
		Check:         features.CheckOff == false,
		Reveal:        features.RevealOff == false,
	}
	return
}

func GetSudokuFeatures( store *db.Store , user_id uint64 ) ( set SudokuFeatureSet , err error ) {
	features := &SudokuFeatures{}
	err = store.Get( db.BucketSudokuFeatures , encryption.Uint64ToBytes( user_id ) , features )
	if errors.Is( err , db.ErrNotFound ) { err = nil }
	if err != nil { return }
	set = features.Set()
	return
}

// SetSudokuFeatures switches game features on or off for one player and
// answers the set as it now stands.
func SetSudokuFeatures( store *db.Store , user_id uint64 , change *SudokuFeatureChange ) ( set SudokuFeatureSet , err error ) {
	err = upsertValue( store , db.BucketSudokuFeatures , encryption.Uint64ToBytes( user_id ) ,
		func() any { return &SudokuFeatures{} } ,
		func( item any ) ( mutate_err error ) {
			features := item.( *SudokuFeatures )
			if change.Hints != nil { features.HintsOff = *change.Hints == false }
			if change.AutoCandidate != nil { features.AutoCandidateOff = *change.AutoCandidate == false }
			if change.Check != nil { features.CheckOff = *change.Check == false }
			if change.Reveal != nil { features.RevealOff = *change.Reveal == false }
			set = features.Set()
			return
		} )
	return
}
