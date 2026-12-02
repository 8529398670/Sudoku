package models

import (
	errors "errors"

	db "sudoku/server/db"
	encryption "sudoku/server/encryption"
)

// upsertValue reads one record (or starts from newItem when there is none),
// lets mutate change it, and writes it back, all in one write transaction so
// two devices saving at once cannot lose each other's change.
func upsertValue( store *db.Store , bucket string , key []byte , newItem func() any , mutate func( item any ) error ) ( err error ) {
	err = store.Write( func( tx *db.Tx ) ( tx_err error ) {
		item := newItem()
		tx_err = tx.Get( bucket , key , item )
		if errors.Is( tx_err , db.ErrNotFound ) {
			item = newItem()
			tx_err = nil
		}
		if tx_err != nil { return }
		if tx_err = mutate( item ); tx_err != nil { return }
		tx_err = tx.Put( bucket , key , item )
		return
	} )
	return
}

// getOrEmpty is tx.Get that leaves out untouched when the record is missing.
func getOrEmpty( tx *db.Tx , bucket string , key []byte , out any ) ( err error ) {
	err = tx.Get( bucket , key , out )
	if errors.Is( err , db.ErrNotFound ) { err = nil }
	return
}

// DeleteSudokuData removes everything the game stored for one player, inside
// the transaction that deletes the account.
func DeleteSudokuData( tx *db.Tx , user_id uint64 ) ( err error ) {
	key := encryption.Uint64ToBytes( user_id )
	for _ , bucket := range []string{ db.BucketSudokuSettings , db.BucketSudokuGames , db.BucketSudokuResults , db.BucketSudokuJournalIndex , db.BucketSudokuFeatures } {
		if err = tx.Delete( bucket , key ); err != nil { return }
	}
	for _ , bucket := range []string{ db.BucketSudokuJournal , db.BucketSudokuVisits } {
		if _ , err = tx.DeletePrefix( bucket , key ); err != nil { return }
	}
	return
}
