package db

import (
	bytes "bytes"

	bolt "go.etcd.io/bbolt"
)

// ForEachPrefix is ForEach over only the keys that start with prefix -- a
// player's journals or visits, which share their user id as a key prefix.
func ( store *Store ) ForEachPrefix( bucket string , prefix []byte , newItem func() any , visit func( key []byte , item any ) bool ) ( err error ) {
	err = store.bolt.View( func( raw *bolt.Tx ) ( tx_err error ) {
		cursor := raw.Bucket( []byte( bucket ) ).Cursor()
		for key , value := cursor.Seek( prefix ); key != nil && bytes.HasPrefix( key , prefix ); key , value = cursor.Next() {
			item := newItem()
			if tx_err = store.decode( bucket , key , value , item ); tx_err != nil { return }
			if visit( append( []byte( nil ) , key... ) , item ) == false { return }
		}
		return
	} )
	return
}

// DeletePrefix removes every key in bucket that starts with prefix, inside
// this transaction.
func ( tx *Tx ) DeletePrefix( bucket string , prefix []byte ) ( removed int , err error ) {
	target := tx.tx.Bucket( []byte( bucket ) )
	doomed := [][]byte{}
	cursor := target.Cursor()
	for key , _ := cursor.Seek( prefix ); key != nil && bytes.HasPrefix( key , prefix ); key , _ = cursor.Next() {
		doomed = append( doomed , append( []byte( nil ) , key... ) )
	}
	for _ , key := range doomed {
		if err = target.Delete( key ); err != nil { return }
	}
	removed = len( doomed )
	return
}
